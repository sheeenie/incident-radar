# Detection service (Python · FastAPI) — not started

See [docs/PLAN.md](../../docs/PLAN.md) Phase 1 and the contract in [docs/api.md](../../docs/api.md) §2.

Suggested layout:

```
detection/
  app/main.py        # FastAPI app + background loop
  app/zscore.py      # pure functions: series in -> anomalies out (easy to test)
  app/iforest.py     # Isolation Forest fit/score
  app/db.py          # psycopg queries
  tests/test_zscore.py
  requirements.txt   # fastapi, uvicorn, psycopg[binary], pandas, scikit-learn, pytest
  Dockerfile
```

Keep the maths in pure functions with no DB and no HTTP, so tests are tiny and fast.
