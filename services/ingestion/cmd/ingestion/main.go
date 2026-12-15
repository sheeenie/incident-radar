// Command ingestion is the entry point of the ingestion service. It reads
// config from environment variables, connects to Postgres, and serves HTTP
// until it gets Ctrl+C or a SIGTERM (which is what `docker stop` sends).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sheeenie/incident-radar/services/ingestion/internal/api"
	"github.com/sheeenie/incident-radar/services/ingestion/internal/store"
)

func main() {
	// Structured JSON logs: one JSON object per line, easy for machines to parse.
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is required, e.g. postgres://radar:radar@localhost:5433/radar")
	}
	port := getenv("PORT", "8080")

	// ctx is cancelled when we receive Ctrl+C / SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := connectWithRetry(ctx, dbURL, log)
	if err != nil {
		return err
	}
	defer db.Close()

	srv := &http.Server{
		Addr:    ":" + port,
		Handler: api.New(db, log).Routes(),
		// Timeouts stop slow or malicious clients from tying up the server.
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
	}

	// Run the server in a goroutine (a lightweight thread) so main can wait
	// for either a server error or a shutdown signal.
	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", srv.Addr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}

	// Graceful shutdown: stop accepting new requests and let in-flight ones
	// finish (up to 10s) so no half-written batch is lost.
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

// connectWithRetry tries the DB a few times, because in Docker Compose the
// database container may still be starting when we start.
func connectWithRetry(ctx context.Context, url string, log *slog.Logger) (*store.Postgres, error) {
	var lastErr error
	for attempt := 1; attempt <= 10; attempt++ {
		db, err := store.Connect(ctx, url)
		if err == nil {
			log.Info("connected to postgres")
			return db, nil
		}
		lastErr = err
		log.Warn("postgres not ready, retrying", "attempt", attempt, "err", err)
		select {
		case <-time.After(2 * time.Second):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return nil, fmt.Errorf("could not connect to postgres: %w", lastErr)
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
