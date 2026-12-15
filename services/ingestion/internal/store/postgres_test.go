package store

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/sheeenie/incident-radar/services/ingestion/internal/model"
)

// This is an integration test: it talks to a real Postgres. It is skipped
// unless TEST_DATABASE_URL is set (CI sets it; locally use `make test-integration`).
func TestPostgresRoundTrip(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	db, err := Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	// A unique service name keeps this test independent of other data.
	svc := fmt.Sprintf("itest-%d", time.Now().UnixNano())
	ts := time.Now().UTC().Truncate(time.Microsecond) // Postgres stores microseconds
	v := 42.5

	if err := db.InsertMetrics(ctx, []model.Metric{{Service: svc, Name: "cpu_pct", Value: &v, Timestamp: ts}}); err != nil {
		t.Fatal(err)
	}
	if err := db.InsertLogs(ctx, []model.LogEntry{{Service: svc, Level: "info", Message: "hi", Timestamp: ts}}); err != nil {
		t.Fatal(err)
	}

	got, err := db.QueryMetrics(ctx, model.MetricQuery{Service: svc, Since: ts.Add(-time.Minute), Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || *got[0].Value != v || !got[0].Timestamp.Equal(ts) {
		t.Fatalf("round trip mismatch: %+v", got)
	}

	// The CHECK constraint in the schema is a second line of defence behind
	// the Go validation.
	bad := 1.0
	if err := db.InsertMetrics(ctx, []model.Metric{{Service: svc, Name: "disk_pct", Value: &bad, Timestamp: ts}}); err == nil {
		t.Fatal("expected the DB CHECK constraint to reject an unknown metric name")
	}
}
