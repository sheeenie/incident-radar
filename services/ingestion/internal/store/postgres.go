// Package store is the Postgres implementation of api.Store.
package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sheeenie/incident-radar/services/ingestion/internal/model"
)

// Postgres wraps a connection pool. A pool keeps a few DB connections open and
// hands them out to concurrent requests. Opening a new connection per request
// would be slow.
type Postgres struct {
	pool *pgxpool.Pool
}

func Connect(ctx context.Context, url string) (*Postgres, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &Postgres{pool: pool}, nil
}

func (p *Postgres) Close() { p.pool.Close() }

func (p *Postgres) Ping(ctx context.Context) error { return p.pool.Ping(ctx) }

// InsertMetrics uses Postgres COPY, its bulk-load protocol. It is much faster
// than one INSERT per row and is all-or-nothing: if one row fails, none are
// written.
func (p *Postgres) InsertMetrics(ctx context.Context, ms []model.Metric) error {
	rows := make([][]any, len(ms))
	for i, m := range ms {
		rows[i] = []any{m.Service, m.Name, *m.Value, m.Timestamp}
	}
	_, err := p.pool.CopyFrom(ctx,
		pgx.Identifier{"metrics"},
		[]string{"service", "name", "value", "ts"},
		pgx.CopyFromRows(rows),
	)
	if err != nil {
		return fmt.Errorf("copy metrics: %w", err)
	}
	return nil
}

func (p *Postgres) InsertLogs(ctx context.Context, ls []model.LogEntry) error {
	rows := make([][]any, len(ls))
	for i, l := range ls {
		rows[i] = []any{l.Service, l.Level, l.Message, l.Timestamp}
	}
	_, err := p.pool.CopyFrom(ctx,
		pgx.Identifier{"logs"},
		[]string{"service", "level", "message", "ts"},
		pgx.CopyFromRows(rows),
	)
	if err != nil {
		return fmt.Errorf("copy logs: %w", err)
	}
	return nil
}

// QueryMetrics uses $1, $2... placeholders. Values are sent separately from
// the SQL text, which is what prevents SQL injection. Never build SQL by
// gluing strings together.
func (p *Postgres) QueryMetrics(ctx context.Context, q model.MetricQuery) ([]model.Metric, error) {
	const sql = `
		SELECT service, name, value, ts
		FROM metrics
		WHERE ts >= $1
		  AND ($2 = '' OR service = $2)
		  AND ($3 = '' OR name = $3)
		ORDER BY ts DESC
		LIMIT $4`

	rows, err := p.pool.Query(ctx, sql, q.Since, q.Service, q.Name, q.Limit)
	if err != nil {
		return nil, fmt.Errorf("query metrics: %w", err)
	}
	defer rows.Close()

	var out []model.Metric
	for rows.Next() {
		var m model.Metric
		var v float64
		if err := rows.Scan(&m.Service, &m.Name, &v, &m.Timestamp); err != nil {
			return nil, fmt.Errorf("scan metric: %w", err)
		}
		m.Value = &v
		m.Timestamp = m.Timestamp.UTC()
		out = append(out, m)
	}
	return out, rows.Err()
}
