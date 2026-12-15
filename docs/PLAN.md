# 2-week build plan (Dec 16 to Dec 30, apply by Jan 5)

Rule: every day ends with a **commit and push**. A green CI badge and a steady commit history are part of what a reviewer sees.

If you fall behind, cut in this order: LLM, then Isolation Forest, then dashboard polish. **Never cut** Go, Postgres, Docker or tests.

---

## Phase 0: Ingestion (done on day 1, now make it yours) · Dec 16–17

Already built: Go service, schema, Compose, simulator, fault injection, CI.

- [ ] Do the first ~20 pages of the [Tour of Go](https://go.dev/tour) (Basics + Methods and interfaces). About 2 hours.
- [ ] Read the Go code in this order: `model/model.go` → `api/server.go` → `store/postgres.go` → `cmd/ingestion/main.go`. Every line has a reason. If you can't explain a line, ask.
- [ ] Break things on purpose: send bad JSON with curl, stop the DB (`docker compose stop db`) and call `/readyz`, then run `make test` and watch what fails.
- [ ] **Add one feature yourself**, so the Go in your repo is genuinely yours. Suggestion: `GET /v1/services` returns the distinct service names. Add a handler, a store method, a fake-store method and a test.
- [ ] Create the GitHub repo `sheeenie/incident-radar`, push, and check that CI turns green.

**You can say:** "I wrote the ingestion service in Go: batch validation, Postgres COPY, graceful shutdown, health and readiness probes."

## Phase 1: Detection service (Python) · Dec 18–21

Folder: `services/detection/`. Contract: [api.md §2](api.md).

1. **Day 1.** FastAPI skeleton: `GET /healthz`, a Dockerfile, added to compose on port 8001. Connect to Postgres with `psycopg`.
2. **Day 2.** **Rolling z-score.** For each (service, metric), take the last 30 minutes. Compute mean and standard deviation over a window that *excludes* the point being scored. Flag the point if |z| > 3. Write the flags to `anomalies` with `INSERT ... ON CONFLICT DO NOTHING`. Run this on a background loop every 10 s.
3. **Day 3.** **Tests** with pytest. A flat series gives no anomalies. A series with one spike gives exactly one anomaly. Test the edge case of zero standard deviation. Add `GET /v1/anomalies`.
4. **Day 4.** **Isolation Forest** (scikit-learn). Features per (service, timestamp): `[cpu, latency, error_rate]`. Fit on the healthy history, score new points. Expose `POST /v1/score` as pure inference. Add a CI job: `pytest`.

**Check it works:** `make incident`, then within about 20 s, rows appear in `anomalies` for payments, and for checkout too (the knock-on effect).

## Phase 2: Incident summariser · Dec 22–24

Folder: `services/summariser/`. Contract: [api.md §3](api.md).

1. **Grouping.** Every 10 s, take the anomalies that have no incident yet. If an open incident had an anomaly in the last 2 minutes, attach them to it. Otherwise open a new incident. Resolve an incident after 5 quiet minutes.
2. **Template summary first** (the fallback): "Latency on payments rose to 6.1σ above normal; checkout followed 20 s later."
3. **LLM summary.** Build a prompt from the anomalies, the recent error logs and the service call graph. Ask for JSON: `{title, likely_cause, next_step}`. Validate it. Use a timeout of about 10 s. On any failure, keep the template version. Put the API key in `.env` and never commit it.
4. Tests: grouping logic (pure function, easy to test), plus the LLM call mocked.

## Holiday buffer · Dec 25–26

Rest, or catch up. Don't start anything new.

## Phase 3: React dashboard · Dec 27–29

Folder: `dashboard/`. `npm create vite@latest dashboard -- --template react-ts`, plus `recharts`.

- One line chart per service (latency), polling `GET /v1/metrics` every 5 s.
- Anomaly points drawn as red dots on the chart.
- Incident cards: title, likely cause, next step, and an "LLM" or "template" badge.
- Serve it from compose (nginx container) on port 5173. Note: you will need CORS headers on the APIs, or a dev proxy in Vite.

## Phase 4: Ship it · Dec 30

- [ ] CI jobs for all services
- [ ] Record `demo.gif` (60 s: healthy → `make incident` → red dots → incident card). Use Kap or the macOS screen recorder, then convert with ffmpeg/gifski.
- [ ] Finish "Design decisions and trade-offs" in the README
- [ ] Fresh clone, `make up`, check it works from zero

## Dec 31 – Jan 4: buffer, polish, CV

- Update your CV. Example bullet: "Built Incident Radar, a containerised AIOps platform (Go, Python/FastAPI, PostgreSQL, React, Docker, GitHub Actions) that ingests service telemetry, detects anomalies (z-score, Isolation Forest) and generates LLM incident summaries."
- Cover letter: link the repo, and quote the ad's "ingestion to inference" wording.
- **Apply by Jan 5.**
