// Package model holds the data types the ingestion service accepts and the
// rules that decide whether a piece of incoming data is valid.
//
// It has no dependencies on HTTP or the database, which makes it trivial to
// unit-test.
package model

import (
	"fmt"
	"math"
	"regexp"
	"time"
)

// MaxBatch is the most items one request may carry.
const MaxBatch = 1000

// maxClockSkew is how far in the future a timestamp may be. Clocks on
// different machines never agree perfectly, so we allow a little slack.
const maxClockSkew = 5 * time.Minute

var serviceRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// metricRanges lists the metric names we accept and their valid [min, max].
var metricRanges = map[string][2]float64{
	"cpu_pct":    {0, 100},
	"latency_ms": {0, math.MaxFloat64},
	"error_rate": {0, 1},
}

var logLevels = map[string]bool{"debug": true, "info": true, "warn": true, "error": true}

// Metric is one measurement, e.g. "payments latency was 132ms at 10:15".
//
// The `json:"..."` tags tell Go's JSON decoder which JSON key maps to which
// field. Value is a pointer (*float64) so we can tell "missing" (nil) apart
// from a real 0.
type Metric struct {
	Service   string    `json:"service"`
	Name      string    `json:"name"`
	Value     *float64  `json:"value"`
	Timestamp time.Time `json:"timestamp"`
}

// LogEntry is one log line emitted by a service.
type LogEntry struct {
	Service   string    `json:"service"`
	Level     string    `json:"level"`
	Message   string    `json:"message"`
	Timestamp time.Time `json:"timestamp"`
}

// MetricQuery describes a read: filters are optional (empty string = any).
type MetricQuery struct {
	Service string
	Name    string
	Since   time.Time
	Limit   int
}

// FieldError explains why one item in a batch was rejected. Index -1 means
// the problem is with the batch as a whole.
type FieldError struct {
	Index   int    `json:"index"`
	Field   string `json:"field"`
	Message string `json:"message"`
}

func (e FieldError) Error() string {
	return fmt.Sprintf("item %d: %s %s", e.Index, e.Field, e.Message)
}

// ValidateMetrics checks a whole batch and returns every problem found (not
// just the first), so the client can fix them all in one go.
func ValidateMetrics(batch []Metric, now time.Time) []FieldError {
	if errs := validateSize(len(batch), "metrics"); errs != nil {
		return errs
	}
	var errs []FieldError
	for i, m := range batch {
		errs = append(errs, validateCommon(i, m.Service, m.Timestamp, now)...)

		rng, known := metricRanges[m.Name]
		switch {
		case !known:
			errs = append(errs, FieldError{i, "name", "must be one of cpu_pct, latency_ms, error_rate"})
		case m.Value == nil:
			errs = append(errs, FieldError{i, "value", "is required"})
		case math.IsNaN(*m.Value) || math.IsInf(*m.Value, 0):
			errs = append(errs, FieldError{i, "value", "must be a finite number"})
		case *m.Value < rng[0] || *m.Value > rng[1]:
			errs = append(errs, FieldError{i, "value", fmt.Sprintf("must be between %g and %g for %s", rng[0], rng[1], m.Name)})
		}
	}
	return errs
}

// ValidateLogs is the same idea for log lines.
func ValidateLogs(batch []LogEntry, now time.Time) []FieldError {
	if errs := validateSize(len(batch), "logs"); errs != nil {
		return errs
	}
	var errs []FieldError
	for i, l := range batch {
		errs = append(errs, validateCommon(i, l.Service, l.Timestamp, now)...)
		if !logLevels[l.Level] {
			errs = append(errs, FieldError{i, "level", "must be one of debug, info, warn, error"})
		}
		if n := len([]rune(l.Message)); n == 0 || n > 2000 {
			errs = append(errs, FieldError{i, "message", "must be 1-2000 characters"})
		}
	}
	return errs
}

func validateSize(n int, field string) []FieldError {
	if n == 0 {
		return []FieldError{{-1, field, "must contain at least one item"}}
	}
	if n > MaxBatch {
		return []FieldError{{-1, field, fmt.Sprintf("must contain at most %d items", MaxBatch)}}
	}
	return nil
}

func validateCommon(i int, service string, ts, now time.Time) []FieldError {
	var errs []FieldError
	if !serviceRe.MatchString(service) {
		errs = append(errs, FieldError{i, "service", "must be 1-64 chars of a-z, 0-9 or '-'"})
	}
	switch {
	case ts.IsZero():
		errs = append(errs, FieldError{i, "timestamp", "is required (RFC 3339)"})
	case ts.After(now.Add(maxClockSkew)):
		errs = append(errs, FieldError{i, "timestamp", "is too far in the future"})
	}
	return errs
}
