# Incident Radar

A mini **AIOps** platform. It ingests telemetry from a fleet of microservices, detects anomalies with explainable ML, and uses an LLM to explain incidents in plain English.

> Status: 🚧 in progress. Ingestion, schema, simulator and CI are done. Detection, summariser and dashboard are next.

<!-- TODO (week 2): put demo.gif here, a 60-second run: healthy → `make incident` → anomalies → LLM summary -->

## Architecture

```mermaid
flowchart LR
    SIM[Simulator<br/>5 fake services<br/>+ fault injection] -->|REST: POST /v1/metrics, /v1/logs| ING[Ingestion<br/>Go]
    ING -->|COPY| DB[(PostgreSQL)]
    DET[Detection<br/>Python · FastAPI<br/>z-score / Isolation Forest] -->|read metrics,<br/>write anomalies| DB
    SUM[Incident summariser<br/>Python · FastAPI] -->|group anomalies,<br/>write incidents| DB
    SUM -->|context| LLM[[LLM API]]
    UI[Dashboard<br/>React] --> ING
    UI --> DET
    UI --> SUM
```

Each box is its own container. The services never call each other directly to do their work. They communicate through the database, so one service can be down without breaking the others.

## Run it

Requirements: Docker Desktop. Go 1.27+ and Python 3.12+ only if you want to run things outside Docker.

```bash
make up                         # build and start everything
make metrics                    # see the latest data points
make incident SERVICE=payments  # simulate an outage for 2 minutes
make logs                       # watch it happen
make down                       # stop
```

| Service     | URL                         | Status |
|-------------|-----------------------------|--------|
| Ingestion   | http://localhost:8080       | ✅     |
| Postgres    | `localhost:5433` (radar/radar) | ✅  |
| Detection   | http://localhost:8001       | ⏳     |
| Summariser  | http://localhost:8002       | ⏳     |
| Dashboard   | http://localhost:5173       | ⏳     |

API contracts: [docs/api.md](docs/api.md) · Schema: [db/migrations/001_init.sql](db/migrations/001_init.sql)

## Tests

```bash
make test               # Go unit tests (no database needed)
make test-integration   # also runs against the real Postgres (needs `make up`)
```

CI runs formatting, vet, tests (with a real Postgres) and a Docker build on every push.

## Design decisions and trade-offs

<!-- Fill this in as you go: reviewers read this section closely. -->

- **Go for ingestion.** It's the hot path: many small requests. Go is fast and handles lots of requests at once, and it compiles to one static binary, which gives a ~10 MB container image.
- **Validate the whole batch, reject the whole batch.** A batch is never half-written. That makes retries safe and makes it obvious to the client what went wrong.
- **Postgres `COPY` for writes.** Bulk loading is much faster than row-by-row INSERTs.
- **Postgres, not a time-series DB.** Simpler to run and good enough at this scale. In production, TimescaleDB or Prometheus would be the next step.
- **Services share the database instead of calling each other.** This keeps coupling low and means no message queue to run. The trade-off is polling latency of a few seconds. Kafka/NATS would be the next step at scale.
- **Explainable model first.** A z-score is easy to justify to an on-call engineer ("latency is 6σ above its 30-min average"). Isolation Forest is added for multi-metric anomalies.
- **LLM with a template fallback.** If the LLM is down or slow, incidents still get a deterministic summary.
