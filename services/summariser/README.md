# Incident summariser (Python · FastAPI) — not started

See [docs/PLAN.md](../../docs/PLAN.md) Phase 2 and the contract in [docs/api.md](../../docs/api.md) §3.

Suggested layout:

```
summariser/
  app/main.py        # FastAPI app + background loop
  app/grouping.py    # pure function: anomalies + open incidents -> assignments
  app/summary.py     # template_summary() and llm_summary() with timeout + fallback
  app/db.py
  tests/test_grouping.py
  tests/test_summary.py   # mock the LLM call
  requirements.txt
  Dockerfile
```

The API key is read from the environment (`LLM_API_KEY` in `.env`, which git ignores). Never hard-code it.
