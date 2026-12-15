# API contracts

These are the agreed "shapes" between services. Each service can be built and
tested on its own as long as it keeps to them. All bodies are JSON and all
timestamps are RFC 3339 in UTC (`2026-12-16T10:15:00Z`).

Errors always look like this:

```json
{
  "error": "validation failed",
  "details": [{ "index": 3, "field": "value", "message": "must be between 0 and 1" }]
}
```

---

## 1. Ingestion service (Go) — `http://localhost:8080` ✅ built

| Method | Path          | Purpose                                         |
|--------|---------------|-------------------------------------------------|
| GET    | `/healthz`    | Liveness: the process is up. Always `200`.      |
| GET    | `/readyz`     | Readiness: process up **and** DB reachable.     |
| POST   | `/v1/metrics` | Ingest a batch of metric points.                |
| POST   | `/v1/logs`    | Ingest a batch of log lines.                    |
| GET    | `/v1/metrics` | Read recent points (for debugging/dashboard).   |

### `POST /v1/metrics`

```json
{
  "metrics": [
    { "service": "payments", "name": "latency_ms", "value": 132.5, "timestamp": "2026-12-16T10:15:00Z" },
    { "service": "payments", "name": "error_rate", "value": 0.004, "timestamp": "2026-12-16T10:15:00Z" }
  ]
}
```

Validation rules. The whole batch is rejected if any item is invalid, so a batch is never half-written:

| Field       | Rule                                                                 |
|-------------|----------------------------------------------------------------------|
| batch       | 1 to 1000 items, body ≤ 1 MB, no unknown fields                      |
| `service`   | lowercase letters, digits, `-`; 1–64 chars                           |
| `name`      | one of `cpu_pct` (0–100), `latency_ms` (≥ 0), `error_rate` (0–1)     |
| `value`     | required, finite number within the range above                       |
| `timestamp` | required, not more than 5 minutes in the future                     |

Responses: `202 Accepted` `{"accepted": 2}` · `400` validation error · `413` body too large · `503` DB down.

### `POST /v1/logs`

```json
{
  "logs": [
    { "service": "payments", "level": "error", "message": "upstream timeout calling db", "timestamp": "2026-12-16T10:15:01Z" }
  ]
}
```

`level` ∈ `debug | info | warn | error`; `message` is 1 to 2000 characters. Other rules are the same as for metrics.

### `GET /v1/metrics?service=payments&name=latency_ms&since=2026-12-16T10:00:00Z&limit=500`

All query params are optional. `since` defaults to 15 minutes ago. `limit` defaults to 500 and is capped at 5000. Results are newest first.

```json
{ "metrics": [ { "service": "payments", "name": "latency_ms", "value": 132.5, "timestamp": "..." } ] }
```

---

## 2. Detection service (Python/FastAPI) — `http://localhost:8001` ⏳ week 2

| Method | Path              | Purpose                                                     |
|--------|-------------------|-------------------------------------------------------------|
| GET    | `/healthz`        | Liveness                                                    |
| POST   | `/v1/detect/run`  | Score the last N minutes now, write to `anomalies`          |
| GET    | `/v1/anomalies`   | `?since=&service=` → list of flagged points                 |
| POST   | `/v1/score`       | Pure inference: send points, get scores back (no DB write)  |

```json
// GET /v1/anomalies response
{ "anomalies": [
  { "id": 17, "service": "payments", "metric_name": "latency_ms", "ts": "...",
    "value": 812.0, "score": 6.3, "method": "zscore", "incident_id": 4 }
] }
```

The detector also runs by itself on a loop (every ~10 s), so `/v1/detect/run` is mostly useful in tests and demos.

---

## 3. Incident summariser (Python/FastAPI) — `http://localhost:8002` ⏳ week 2

| Method | Path                  | Purpose                                    |
|--------|-----------------------|--------------------------------------------|
| GET    | `/healthz`            | Liveness                                   |
| GET    | `/v1/incidents`       | `?status=open` → list incidents            |
| GET    | `/v1/incidents/{id}`  | One incident with its anomalies            |

```json
{ "id": 4, "status": "open", "opened_at": "...", "services": ["payments", "checkout"],
  "title": "Payments latency spike with rising errors",
  "likely_cause": "Payments is timing out on its database; checkout errors follow from that.",
  "next_step": "Check payments DB connection pool and recent deploys.",
  "summary_source": "llm",
  "anomalies": [ /* same shape as above */ ] }
```

Grouping rule (simple and explainable): an unassigned anomaly joins an open incident if that incident had an anomaly in the last 2 minutes. Otherwise it opens a new incident. An incident resolves after 5 minutes with no new anomalies.

---

## 4. Dashboard (React) — `http://localhost:5173` ⏳ week 2

The dashboard has no API of its own. It reads from the three services above.
