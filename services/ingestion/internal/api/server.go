// Package api is the HTTP layer: it turns requests into calls on a Store and
// turns results back into JSON responses.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/sheeenie/incident-radar/services/ingestion/internal/model"
)

const maxBodyBytes = 1 << 20 // 1 MB

// Store is everything the HTTP layer needs from the database.
//
// It's an interface, which means "anything with these methods". The real
// implementation talks to Postgres. The tests use a fake one in memory, so
// handler tests don't need a database at all. This is called "dependency
// injection".
type Store interface {
	InsertMetrics(ctx context.Context, ms []model.Metric) error
	InsertLogs(ctx context.Context, ls []model.LogEntry) error
	QueryMetrics(ctx context.Context, q model.MetricQuery) ([]model.Metric, error)
	Ping(ctx context.Context) error
}

type Server struct {
	store Store
	log   *slog.Logger
	now   func() time.Time // swappable in tests
}

func New(store Store, log *slog.Logger) *Server {
	return &Server{store: store, log: log, now: time.Now}
}

// Routes wires URL patterns to handler functions. Since Go 1.22 the standard
// library router understands "METHOD /path", so we need no web framework.
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("POST /v1/metrics", s.postMetrics)
	mux.HandleFunc("POST /v1/logs", s.postLogs)
	mux.HandleFunc("GET /v1/metrics", s.getMetrics)
	return s.logRequests(mux)
}

// --- handlers ---------------------------------------------------------------

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.store.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

type metricsRequest struct {
	Metrics []model.Metric `json:"metrics"`
}

func (s *Server) postMetrics(w http.ResponseWriter, r *http.Request) {
	var req metricsRequest
	if !s.decode(w, r, &req) {
		return
	}
	if errs := model.ValidateMetrics(req.Metrics, s.now()); len(errs) > 0 {
		writeValidationError(w, errs)
		return
	}
	if err := s.store.InsertMetrics(r.Context(), req.Metrics); err != nil {
		s.log.Error("insert metrics failed", "err", err, "count", len(req.Metrics))
		writeError(w, http.StatusServiceUnavailable, "could not store metrics")
		return
	}
	// 202 Accepted: "got it and stored it". Downstream processing (detection)
	// happens later, asynchronously.
	writeJSON(w, http.StatusAccepted, map[string]int{"accepted": len(req.Metrics)})
}

type logsRequest struct {
	Logs []model.LogEntry `json:"logs"`
}

func (s *Server) postLogs(w http.ResponseWriter, r *http.Request) {
	var req logsRequest
	if !s.decode(w, r, &req) {
		return
	}
	if errs := model.ValidateLogs(req.Logs, s.now()); len(errs) > 0 {
		writeValidationError(w, errs)
		return
	}
	if err := s.store.InsertLogs(r.Context(), req.Logs); err != nil {
		s.log.Error("insert logs failed", "err", err, "count", len(req.Logs))
		writeError(w, http.StatusServiceUnavailable, "could not store logs")
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]int{"accepted": len(req.Logs)})
}

func (s *Server) getMetrics(w http.ResponseWriter, r *http.Request) {
	q := model.MetricQuery{
		Service: r.URL.Query().Get("service"),
		Name:    r.URL.Query().Get("name"),
		Since:   s.now().Add(-15 * time.Minute),
		Limit:   500,
	}
	if v := r.URL.Query().Get("since"); v != "" {
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			writeError(w, http.StatusBadRequest, "since must be RFC 3339, e.g. 2026-12-16T10:00:00Z")
			return
		}
		q.Since = t
	}
	if v := r.URL.Query().Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 5000 {
			writeError(w, http.StatusBadRequest, "limit must be an integer between 1 and 5000")
			return
		}
		q.Limit = n
	}

	ms, err := s.store.QueryMetrics(r.Context(), q)
	if err != nil {
		s.log.Error("query metrics failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "could not read metrics")
		return
	}
	if ms == nil {
		ms = []model.Metric{} // return [] rather than null
	}
	writeJSON(w, http.StatusOK, map[string]any{"metrics": ms})
}

// --- helpers ----------------------------------------------------------------

// decode reads a JSON body strictly: size-limited, no unknown fields, exactly
// one JSON object. It writes the error response itself and returns false on
// failure.
func (s *Server) decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "body must be at most 1 MB")
			return false
		}
		writeError(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return false
	}
	if dec.More() {
		writeError(w, http.StatusBadRequest, "body must contain a single JSON object")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeValidationError(w http.ResponseWriter, errs []model.FieldError) {
	writeJSON(w, http.StatusBadRequest, map[string]any{"error": "validation failed", "details": errs})
}

// statusRecorder remembers the status code so the logger can report it.
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// logRequests is "middleware": a wrapper that runs around every request. Here
// it logs method, path, status and duration as structured JSON, which is what
// log platforms (and our own AIOps story) want.
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		if r.URL.Path == "/healthz" {
			return // health checks are noise
		}
		s.log.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}
