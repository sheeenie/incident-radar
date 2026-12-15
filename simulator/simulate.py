"""Fake fleet of microservices that send metrics and logs to the ingestion service.

Normal behaviour is random noise around a healthy baseline. When an incident is
active, the target service degrades (latency up 6x, errors up, CPU pegged) and
a downstream service it calls gets slightly worse too, so the anomalies cluster
like a real outage.

Trigger an incident by writing control/incident.json, which is what
`make incident` does:
    {"service": "payments", "until": "2026-12-16T10:20:00Z"}

Standard library only, so there is nothing to install.
"""

from __future__ import annotations

import json
import os
import random
import time
import urllib.error
import urllib.request
from datetime import datetime, timedelta, timezone
from pathlib import Path

INGEST_URL = os.environ.get("INGEST_URL", "http://localhost:8080")
INTERVAL_S = float(os.environ.get("INTERVAL_SECONDS", "5"))
BACKFILL_MINUTES = int(os.environ.get("BACKFILL_MINUTES", "0"))
CONTROL_FILE = Path(os.environ.get("CONTROL_FILE", "/control/incident.json"))

# service -> healthy baseline (mean, stddev) for each metric
FLEET = {
    "checkout":  {"cpu_pct": (40, 5), "latency_ms": (180, 20), "error_rate": (0.004, 0.002)},
    "payments":  {"cpu_pct": (35, 4), "latency_ms": (120, 15), "error_rate": (0.003, 0.001)},
    "search":    {"cpu_pct": (55, 8), "latency_ms": (90, 12),  "error_rate": (0.002, 0.001)},
    "auth":      {"cpu_pct": (25, 3), "latency_ms": (45, 6),   "error_rate": (0.001, 0.0005)},
    "inventory": {"cpu_pct": (30, 4), "latency_ms": (70, 10),  "error_rate": (0.002, 0.001)},
}

# Who calls whom: if payments breaks, checkout (which calls it) suffers too.
CALLERS = {"payments": "checkout", "inventory": "checkout", "auth": "checkout"}

INCIDENT_LOGS = [
    "upstream timeout calling postgres after 5000ms",
    "connection pool exhausted (max=20)",
    "circuit breaker OPEN for dependency db-primary",
    "retrying request, attempt 3/3",
]


def active_incident(now: datetime) -> str | None:
    """Return the service currently in trouble, if any."""
    try:
        data = json.loads(CONTROL_FILE.read_text())
        until = datetime.fromisoformat(data["until"].replace("Z", "+00:00"))
        return data["service"] if now < until else None
    except (FileNotFoundError, KeyError, ValueError):
        return None


def clamp(name: str, v: float) -> float:
    upper = {"cpu_pct": 100.0, "error_rate": 1.0}.get(name, float("inf"))
    return round(min(max(v, 0.0), upper), 5)


def sample(service: str, broken: str | None, ts: datetime) -> tuple[list[dict], list[dict]]:
    metrics, logs = [], []
    stamp = ts.strftime("%Y-%m-%dT%H:%M:%S.%f")[:-3] + "Z"
    for name, (mean, sd) in FLEET[service].items():
        v = random.gauss(mean, sd)
        if broken == service:  # the root cause
            v = {"cpu_pct": 92 + random.random() * 6,
                 "latency_ms": mean * 6 + random.gauss(0, sd * 3),
                 "error_rate": 0.12 + random.random() * 0.08}[name]
        elif broken and CALLERS.get(broken) == service:  # knock-on effect
            v = {"cpu_pct": v, "latency_ms": v * 2.5, "error_rate": v + 0.04}[name]
        metrics.append({"service": service, "name": name, "value": clamp(name, v), "timestamp": stamp})

    if broken == service:
        logs.append({"service": service, "level": "error", "message": random.choice(INCIDENT_LOGS), "timestamp": stamp})
    elif random.random() < 0.05:
        logs.append({"service": service, "level": "info", "message": "request handled", "timestamp": stamp})
    return metrics, logs


def post(path: str, payload: dict) -> None:
    req = urllib.request.Request(
        INGEST_URL + path,
        data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json"},
        method="POST",
    )
    try:
        with urllib.request.urlopen(req, timeout=5) as resp:
            resp.read()
    except urllib.error.HTTPError as e:
        print(f"POST {path} -> {e.code}: {e.read().decode()[:300]}", flush=True)
    except urllib.error.URLError as e:
        print(f"POST {path} failed: {e.reason}", flush=True)


def send_tick(ts: datetime, broken: str | None) -> None:
    metrics, logs = [], []
    for service in FLEET:
        m, l = sample(service, broken, ts)
        metrics += m
        logs += l
    post("/v1/metrics", {"metrics": metrics})
    if logs:
        post("/v1/logs", {"logs": logs})


def wait_for_ingestion() -> None:
    for _ in range(30):
        try:
            with urllib.request.urlopen(INGEST_URL + "/readyz", timeout=2) as r:
                if r.status == 200:
                    return
        except (urllib.error.URLError, OSError):
            pass
        print("waiting for ingestion service...", flush=True)
        time.sleep(2)
    raise SystemExit("ingestion service never became ready")


def main() -> None:
    wait_for_ingestion()

    if BACKFILL_MINUTES:
        start = datetime.now(timezone.utc) - timedelta(minutes=BACKFILL_MINUTES)
        steps = int(BACKFILL_MINUTES * 60 / INTERVAL_S)
        print(f"backfilling {BACKFILL_MINUTES} min of healthy history ({steps} ticks)", flush=True)
        for i in range(steps):
            send_tick(start + timedelta(seconds=i * INTERVAL_S), broken=None)

    print(f"streaming every {INTERVAL_S}s to {INGEST_URL} (services: {', '.join(FLEET)})", flush=True)
    last_state = None
    while True:
        now = datetime.now(timezone.utc)
        broken = active_incident(now)
        if broken != last_state:
            print(f"INCIDENT STARTED on {broken}" if broken else "all services healthy", flush=True)
            last_state = broken
        send_tick(now, broken)
        time.sleep(INTERVAL_S)


if __name__ == "__main__":
    main()
