-- Incident Radar: initial schema.
-- Postgres runs every *.sql file in /docker-entrypoint-initdb.d the FIRST time
-- the data volume is created. To re-run it: `make reset` (wipes the data).

-- ---------------------------------------------------------------------------
-- Raw telemetry, written by the Go ingestion service.
-- ---------------------------------------------------------------------------

CREATE TABLE metrics (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    service     TEXT             NOT NULL,              -- e.g. 'payments'
    name        TEXT             NOT NULL
                CHECK (name IN ('cpu_pct', 'latency_ms', 'error_rate')),
    value       DOUBLE PRECISION NOT NULL,
    ts          TIMESTAMPTZ      NOT NULL,              -- when it was measured
    received_at TIMESTAMPTZ      NOT NULL DEFAULT now() -- when we stored it
);

-- The detector's main question is "recent values of metric X for service Y",
-- so index exactly that, newest first.
CREATE INDEX metrics_service_name_ts_idx ON metrics (service, name, ts DESC);
CREATE INDEX metrics_ts_idx              ON metrics (ts DESC);

CREATE TABLE logs (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    service     TEXT        NOT NULL,
    level       TEXT        NOT NULL CHECK (level IN ('debug', 'info', 'warn', 'error')),
    message     TEXT        NOT NULL,
    ts          TIMESTAMPTZ NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX logs_service_ts_idx ON logs (service, ts DESC);

-- ---------------------------------------------------------------------------
-- Derived data: written by the Python services (week 2).
-- ---------------------------------------------------------------------------

-- An incident groups anomalies that happened close together in time.
-- The summariser fills in title / likely_cause / next_step.
CREATE TABLE incidents (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    status         TEXT        NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'resolved')),
    opened_at      TIMESTAMPTZ NOT NULL,
    resolved_at    TIMESTAMPTZ,
    services       TEXT[]      NOT NULL,                -- services involved
    title          TEXT,
    likely_cause   TEXT,
    next_step      TEXT,
    summary_source TEXT CHECK (summary_source IN ('llm', 'template')),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX incidents_opened_at_idx ON incidents (opened_at DESC);

-- One row per data point the detector flagged as abnormal.
CREATE TABLE anomalies (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    service     TEXT             NOT NULL,
    metric_name TEXT             NOT NULL,
    ts          TIMESTAMPTZ      NOT NULL,
    value       DOUBLE PRECISION NOT NULL,
    score       DOUBLE PRECISION NOT NULL,  -- z-score, or isolation-forest score
    method      TEXT             NOT NULL CHECK (method IN ('zscore', 'isolation_forest')),
    incident_id BIGINT REFERENCES incidents (id) ON DELETE SET NULL,
    detected_at TIMESTAMPTZ      NOT NULL DEFAULT now(),
    -- Running the detector twice over the same window must not create duplicates
    -- (this makes the detector "idempotent").
    UNIQUE (service, metric_name, ts, method)
);

CREATE INDEX anomalies_ts_idx ON anomalies (ts DESC);
-- Partial index: the summariser only ever looks for anomalies not yet in an incident.
CREATE INDEX anomalies_unassigned_idx ON anomalies (detected_at) WHERE incident_id IS NULL;
