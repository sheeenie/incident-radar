package model

import (
	"math"
	"testing"
	"time"
)

func f(v float64) *float64 { return &v }

var now = time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

// This is a "table-driven test", the standard Go testing style: a list of
// cases, then one loop that runs them all.
func TestValidateMetrics(t *testing.T) {
	valid := Metric{Service: "payments", Name: "latency_ms", Value: f(120), Timestamp: now}

	tests := []struct {
		name      string
		mutate    func(m *Metric)
		wantField string // "" means we expect no error
	}{
		{"valid", func(m *Metric) {}, ""},
		{"zero is a real value", func(m *Metric) { m.Name = "error_rate"; m.Value = f(0) }, ""},
		{"missing value", func(m *Metric) { m.Value = nil }, "value"},
		{"unknown metric", func(m *Metric) { m.Name = "disk_pct" }, "name"},
		{"cpu above 100", func(m *Metric) { m.Name = "cpu_pct"; m.Value = f(101) }, "value"},
		{"error rate above 1", func(m *Metric) { m.Name = "error_rate"; m.Value = f(1.5) }, "value"},
		{"negative latency", func(m *Metric) { m.Value = f(-1) }, "value"},
		{"NaN", func(m *Metric) { m.Value = f(math.NaN()) }, "value"},
		{"bad service name", func(m *Metric) { m.Service = "Payments Service" }, "service"},
		{"empty service", func(m *Metric) { m.Service = "" }, "service"},
		{"missing timestamp", func(m *Metric) { m.Timestamp = time.Time{} }, "timestamp"},
		{"far future", func(m *Metric) { m.Timestamp = now.Add(time.Hour) }, "timestamp"},
		{"small clock skew ok", func(m *Metric) { m.Timestamp = now.Add(time.Minute) }, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m := valid
			tc.mutate(&m)
			errs := ValidateMetrics([]Metric{m}, now)

			if tc.wantField == "" {
				if len(errs) != 0 {
					t.Fatalf("expected no errors, got %v", errs)
				}
				return
			}
			if len(errs) != 1 || errs[0].Field != tc.wantField {
				t.Fatalf("expected one error on %q, got %v", tc.wantField, errs)
			}
		})
	}
}

func TestValidateMetricsBatchSize(t *testing.T) {
	if errs := ValidateMetrics(nil, now); len(errs) != 1 || errs[0].Index != -1 {
		t.Fatalf("empty batch should fail with index -1, got %v", errs)
	}
	big := make([]Metric, MaxBatch+1)
	if errs := ValidateMetrics(big, now); len(errs) != 1 || errs[0].Index != -1 {
		t.Fatalf("oversized batch should fail with index -1, got %v", errs)
	}
}

func TestValidateMetricsReportsAllErrors(t *testing.T) {
	batch := []Metric{
		{Service: "ok", Name: "cpu_pct", Value: f(10), Timestamp: now},
		{Service: "BAD", Name: "cpu_pct", Value: f(10), Timestamp: now},
		{Service: "ok", Name: "cpu_pct", Value: nil, Timestamp: now},
	}
	errs := ValidateMetrics(batch, now)
	if len(errs) != 2 || errs[0].Index != 1 || errs[1].Index != 2 {
		t.Fatalf("expected errors for items 1 and 2, got %v", errs)
	}
}

func TestValidateLogs(t *testing.T) {
	good := LogEntry{Service: "auth", Level: "error", Message: "boom", Timestamp: now}
	if errs := ValidateLogs([]LogEntry{good}, now); len(errs) != 0 {
		t.Fatalf("expected valid, got %v", errs)
	}
	bad := good
	bad.Level = "fatal"
	bad.Message = ""
	if errs := ValidateLogs([]LogEntry{bad}, now); len(errs) != 2 {
		t.Fatalf("expected 2 errors (level, message), got %v", errs)
	}
}
