# Glossary: words you should be able to use in the interview

Grouped by topic. ⭐ marks terms an AIOps interviewer is likely to use.

## AIOps and operations

| Term | Meaning, with an example from this project |
|---|---|
| ⭐ **AIOps** | Using data and ML to help run IT systems: spotting problems, grouping alerts, suggesting causes. This whole repo. |
| ⭐ **Observability** | How well you can tell what's happening inside a system from what it outputs. |
| ⭐ **Telemetry** | The data systems emit about themselves. Our metrics and logs. |
| ⭐ **Metrics / logs / traces** | The "three pillars" of observability. Metrics are numbers over time (latency). Logs are text events ("timeout calling db"). Traces follow one request across services. We do metrics and logs. |
| **Golden signals** | Google's SRE big four: latency, traffic, errors, saturation. We use latency, error_rate and CPU (saturation). |
| ⭐ **Incident** | Something is broken or degraded for users. We group related anomalies into one incident. |
| ⭐ **Alert fatigue** | Too many alerts, so people ignore them. AIOps tackles it by grouping alerts (one incident instead of 40 alerts). |
| ⭐ **Root cause analysis (RCA)** | Finding *why*, not just *what*. Our LLM step proposes a likely cause. |
| ⭐ **MTTD / MTTR** | Mean time to detect / to resolve. The numbers AIOps is meant to bring down. |
| **SLI / SLO / SLA** | Indicator ("99th-percentile latency"), objective (our internal target: "p99 < 300 ms"), agreement (the contract with customers). |
| **On-call** | The engineer who gets paged when things break. |
| **SRE** | Site Reliability Engineering: running operations as a software problem. |
| **Runbook** | Step-by-step instructions for a known problem. Our `next_step` field is a mini runbook. |
| **Blast radius / knock-on effect** | How far a failure spreads. Payments breaks, so checkout also degrades. |
| **Fault injection / chaos engineering** | Breaking things on purpose to test detection. `make incident`. |

## Data and ML

| Term | Meaning |
|---|---|
| ⭐ **Ingestion** | Taking data in from outside, validating it and storing it. Our Go service. |
| ⭐ **Data pipeline** | The chain of steps from raw data to a result: ingest → store → detect → summarise. |
| **Batch vs streaming** | Processing data in chunks vs continuously as it arrives. We use micro-batches (every 5–10 s). |
| **Time series** | Values indexed by time. Each (service, metric) pair is one time series. |
| ⭐ **Anomaly detection** | Finding data points that don't fit normal behaviour. |
| **Baseline** | What "normal" looks like. Our 30-minute backfill gives the detector a baseline. |
| ⭐ **Z-score** | How many standard deviations a value is from the mean: `(x − mean) / std`. Above 3 is usually treated as abnormal. Easy to explain. |
| **Rolling window** | Computing stats over only the last N minutes, so "normal" can drift over time. |
| ⭐ **Isolation Forest** | Unsupervised ML model. It builds random trees and treats points that are easy to *isolate* (few splits needed) as anomalies. Works across several metrics at once. |
| **Supervised / unsupervised** | Learning with labelled examples vs without. Anomaly detection is usually unsupervised: nobody labels outages in advance. |
| ⭐ **Training vs inference** | Training is learning the model from data. Inference is using the trained model to score new data. "Ingestion to inference" covers the whole pipeline. |
| **Model serving** | Putting a model behind an API so other systems can call it (`POST /v1/score`). |
| ⭐ **False positive / false negative** | Flagged but fine / broken but missed. Too many false positives cause alert fatigue. |
| **Precision / recall** | Precision: of the things you flagged, how many were real. Recall: of the real problems, how many you caught. |
| **Seasonality** | Regular patterns, such as daily traffic peaks. Not modelled here. A good "future work" point. |
| **Explainability** | Being able to say *why* the model flagged something. Ops engineers won't trust a black box. |

## LLMs

| Term | Meaning |
|---|---|
| **LLM** | Large language model. We send it incident context and get back a plain-English summary. |
| **Prompt / context** | What you send the model. Better context (anomalies, logs, call graph) gives better answers. |
| **Structured output** | Asking the model for JSON so code can parse the answer. |
| ⭐ **Hallucination** | The model confidently says something false. Mitigated by giving real context, validating output and labelling it "likely cause", not "the cause". |
| **Fallback** | What happens when the LLM fails: the template summary. |
| **RAG** | Retrieval-augmented generation: look up relevant documents (e.g. runbooks) and add them to the prompt. Good future work. |

## Backend and architecture

| Term | Meaning |
|---|---|
| ⭐ **Microservices** | Small, independently deployable services, each doing one job. We have 4. |
| **Monolith** | One big application. Simpler, and fine for many teams. Know the trade-off. |
| ⭐ **REST API** | HTTP + JSON, with resources at URLs (`POST /v1/metrics`). |
| ⭐ **API contract** | The agreed request/response shapes ([api.md](api.md)). Lets teams work in parallel. |
| **API versioning** | The `/v1/` in the path, so `/v2/` can change things without breaking old clients. |
| **HTTP status codes** | 200 OK, 202 Accepted, 400 bad input (client's fault), 413 too large, 503 dependency down (server's fault). |
| **Validation** | Rejecting bad data at the door, before it pollutes everything downstream. |
| ⭐ **Idempotent** | Doing it twice has the same effect as doing it once. Our detector's `ON CONFLICT DO NOTHING`. |
| **Middleware** | Code that wraps every request: our request logger. |
| ⭐ **Structured logging** | Logs as JSON fields, not free text, so machines can search and aggregate them. |
| ⭐ **Health check: liveness vs readiness** | `/healthz` means "process alive". `/readyz` means "alive *and* able to do work (DB reachable)". Kubernetes uses both. |
| **Graceful shutdown** | On stop, finish in-flight requests before exiting, so no data is lost. |
| **Coupling** | How much services depend on each other. Ours communicate through the DB, which means low coupling. |
| **Message queue (Kafka, NATS, RabbitMQ)** | A buffer between producers and consumers. The scale-up path for us. |

## Databases

| Term | Meaning |
|---|---|
| ⭐ **PostgreSQL** | Open-source relational database. Tables, SQL, strong guarantees. |
| **Schema** | Table definitions. **Migration**: a versioned file that changes the schema (`001_init.sql`). |
| **Primary key / foreign key** | Unique row id / a reference to another table's row (`anomalies.incident_id → incidents.id`). |
| ⭐ **Index** | A lookup structure that makes queries fast. Ours matches the detector's query: `(service, name, ts DESC)`. |
| **Partial index** | An index on only some rows (`WHERE incident_id IS NULL`). |
| **CHECK constraint** | A rule the DB enforces itself, as a second line of defence. |
| **Transaction / atomic** | All or nothing. |
| **COPY** | Postgres bulk-load command, much faster than many INSERTs. |
| **Connection pool** | Reusing a few open DB connections instead of opening one per request. |
| ⭐ **SQL injection** | An attack where input becomes SQL. Prevented with `$1` placeholders. |
| **Time-series DB** | DBs specialised for metrics (TimescaleDB, Prometheus, InfluxDB). |

## Containers and DevOps

| Term | Meaning |
|---|---|
| ⭐ **Container** | A packaged app plus its dependencies that runs the same everywhere. Lighter than a VM. |
| **Image vs container** | Image is the blueprint (built from a Dockerfile). Container is a running instance of it. |
| **Dockerfile** | The recipe for an image. |
| **Multi-stage build** | Build in a big image, ship only the result in a tiny one. Our Go image is about 10 MB. |
| **Docker Compose** | Runs several containers together from one YAML file. |
| **Volume** | Storage that outlives the container (`pgdata`). |
| ⭐ **Kubernetes (K8s)** | Runs containers across many machines: scaling, restarts, rolling deploys. Compose for production. Know what it is, not needed here. |
| ⭐ **CI/CD** | Continuous integration (build and test every push) / continuous delivery (deploy automatically). |
| **GitHub Actions** | GitHub's CI. Our `.github/workflows/ci.yml`. |
| **Infrastructure as code** | Infrastructure defined in files (Compose, Terraform), version-controlled. |

## Industry tools worth recognising

**Prometheus** (metrics) · **Grafana** (dashboards) · **OpenTelemetry** (standard for collecting telemetry) · **Elasticsearch / Loki** (logs) · **Jaeger** (traces) · **PagerDuty** (paging on-call) · **Datadog / Dynatrace / Splunk** (commercial observability and AIOps platforms).

"Incident Radar is a mini version of what Datadog or Dynatrace do: OpenTelemetry-style ingestion, Prometheus-like metrics, plus AI-assisted RCA."

---

## Go terms (for reading the ingestion code)

| Term | Meaning |
|---|---|
| **module / package** | Module = the project (`go.mod`). Package = a folder of `.go` files. |
| **struct** | A record type with fields (`Metric`). No classes in Go. |
| **method** | A function attached to a type: `func (s *Server) healthz(...)`. |
| **pointer (`*T`, `&x`)** | A reference to a value. We use `*float64` so "missing" (nil) is different from 0. |
| **interface** | "Anything with these methods" (`Store`). Lets tests swap in a fake. |
| **error values** | Go has no exceptions. Functions return `(result, error)` and you check `if err != nil`. |
| **goroutine** | A lightweight thread: `go func(){...}()`. Thousands are cheap. |
| **channel** | A pipe between goroutines (`errCh`). |
| **context** | Carries deadlines and cancellation through calls (shutdown, timeouts). |
| **defer** | Run this when the function returns (`defer db.Close()`). |
| **gofmt / go vet** | The official formatter / bug-finder. CI runs both. |

## Your 60-second pitch

> "Incident Radar is a small AIOps platform. A simulator acts as a fleet of five microservices and sends latency, error-rate and CPU metrics to a Go ingestion service, which validates them and bulk-loads them into Postgres. A Python detection service flags anomalies, starting with an explainable rolling z-score and adding an Isolation Forest for multi-metric patterns. A summariser groups anomalies that happen close together into incidents and asks an LLM for a likely cause and next step, with a template fallback if the LLM fails. A React dashboard shows it live. It all runs with one `docker compose up`, with CI on every push. I can inject an outage and you watch it detected and explained in about 30 seconds."
