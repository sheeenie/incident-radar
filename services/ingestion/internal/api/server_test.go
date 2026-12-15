package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sheeenie/incident-radar/services/ingestion/internal/model"
)

// fakeStore is an in-memory Store used only in tests.
type fakeStore struct {
	metrics []model.Metric
	logs    []model.LogEntry
	failErr error
}

func (f *fakeStore) InsertMetrics(_ context.Context, ms []model.Metric) error {
	if f.failErr != nil {
		return f.failErr
	}
	f.metrics = append(f.metrics, ms...)
	return nil
}

func (f *fakeStore) InsertLogs(_ context.Context, ls []model.LogEntry) error {
	if f.failErr != nil {
		return f.failErr
	}
	f.logs = append(f.logs, ls...)
	return nil
}

func (f *fakeStore) QueryMetrics(_ context.Context, _ model.MetricQuery) ([]model.Metric, error) {
	return f.metrics, f.failErr
}

func (f *fakeStore) Ping(context.Context) error { return f.failErr }

var fixedNow = time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

func newTestServer(store *fakeStore) http.Handler {
	s := New(store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.now = func() time.Time { return fixedNow }
	return s.Routes()
}

// do sends a request through the router without opening a real network port.
func do(t *testing.T, h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestPostMetricsAccepted(t *testing.T) {
	store := &fakeStore{}
	h := newTestServer(store)

	body := `{"metrics":[
		{"service":"payments","name":"latency_ms","value":120.5,"timestamp":"2026-12-16T09:59:00Z"},
		{"service":"payments","name":"error_rate","value":0,"timestamp":"2026-12-16T09:59:00Z"}
	]}`
	rec := do(t, h, http.MethodPost, "/v1/metrics", body)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if len(store.metrics) != 2 {
		t.Fatalf("stored %d metrics, want 2", len(store.metrics))
	}
	if *store.metrics[1].Value != 0 {
		t.Fatalf("zero value not preserved")
	}
}

func TestPostMetricsValidationRejectsWholeBatch(t *testing.T) {
	store := &fakeStore{}
	h := newTestServer(store)

	body := `{"metrics":[
		{"service":"payments","name":"latency_ms","value":120,"timestamp":"2026-12-16T09:59:00Z"},
		{"service":"payments","name":"cpu_pct","value":250,"timestamp":"2026-12-16T09:59:00Z"}
	]}`
	rec := do(t, h, http.MethodPost, "/v1/metrics", body)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
	if len(store.metrics) != 0 {
		t.Fatalf("nothing should be stored when any item is invalid")
	}
	var resp struct {
		Details []model.FieldError `json:"details"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Details) != 1 || resp.Details[0].Index != 1 || resp.Details[0].Field != "value" {
		t.Fatalf("unexpected details: %+v", resp.Details)
	}
}

func TestPostMetricsBadJSON(t *testing.T) {
	h := newTestServer(&fakeStore{})
	cases := map[string]string{
		"not json":      `hello`,
		"unknown field": `{"metrics":[],"extra":1}`,
		"two objects":   `{"metrics":[]} {"metrics":[]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			if rec := do(t, h, http.MethodPost, "/v1/metrics", body); rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400", rec.Code)
			}
		})
	}
}

func TestPostMetricsTooLarge(t *testing.T) {
	h := newTestServer(&fakeStore{})
	body := `{"metrics":"` + strings.Repeat("x", maxBodyBytes) + `"}`
	if rec := do(t, h, http.MethodPost, "/v1/metrics", body); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
}

func TestPostMetricsDBDown(t *testing.T) {
	h := newTestServer(&fakeStore{failErr: errors.New("connection refused")})
	body := `{"metrics":[{"service":"a","name":"cpu_pct","value":1,"timestamp":"2026-12-16T09:59:00Z"}]}`
	if rec := do(t, h, http.MethodPost, "/v1/metrics", body); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestPostLogs(t *testing.T) {
	store := &fakeStore{}
	h := newTestServer(store)
	body := `{"logs":[{"service":"auth","level":"error","message":"timeout","timestamp":"2026-12-16T09:59:00Z"}]}`
	if rec := do(t, h, http.MethodPost, "/v1/logs", body); rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if len(store.logs) != 1 {
		t.Fatalf("stored %d logs, want 1", len(store.logs))
	}
}

func TestGetMetricsParams(t *testing.T) {
	h := newTestServer(&fakeStore{})
	if rec := do(t, h, http.MethodGet, "/v1/metrics?since=yesterday", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad since: status = %d, want 400", rec.Code)
	}
	if rec := do(t, h, http.MethodGet, "/v1/metrics?limit=0", ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("bad limit: status = %d, want 400", rec.Code)
	}
	rec := do(t, h, http.MethodGet, "/v1/metrics", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"metrics":[]`) {
		t.Fatalf("empty result should be [], got %d %s", rec.Code, rec.Body)
	}
}

func TestHealthAndReady(t *testing.T) {
	if rec := do(t, newTestServer(&fakeStore{}), http.MethodGet, "/healthz", ""); rec.Code != http.StatusOK {
		t.Fatalf("healthz = %d", rec.Code)
	}
	if rec := do(t, newTestServer(&fakeStore{}), http.MethodGet, "/readyz", ""); rec.Code != http.StatusOK {
		t.Fatalf("readyz = %d", rec.Code)
	}
	down := newTestServer(&fakeStore{failErr: errors.New("down")})
	if rec := do(t, down, http.MethodGet, "/readyz", ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("readyz with DB down = %d, want 503", rec.Code)
	}
}

func TestWrongMethod(t *testing.T) {
	if rec := do(t, newTestServer(&fakeStore{}), http.MethodDelete, "/v1/metrics", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}
