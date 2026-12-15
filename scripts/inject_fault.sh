#!/usr/bin/env bash
# Fault injection for the demo: makes one service "break" for N seconds.
# Usage: scripts/inject_fault.sh [service] [seconds]
#        scripts/inject_fault.sh payments 120
set -euo pipefail

SERVICE="${1:-payments}"
SECONDS_LONG="${2:-120}"
DIR="$(cd "$(dirname "$0")/.." && pwd)/simulator/control"

UNTIL="$(python3 -c "import datetime as d; print((d.datetime.now(d.timezone.utc)+d.timedelta(seconds=$SECONDS_LONG)).strftime('%Y-%m-%dT%H:%M:%SZ'))")"

mkdir -p "$DIR"
printf '{"service": "%s", "until": "%s"}\n' "$SERVICE" "$UNTIL" > "$DIR/incident.json"
echo "Injected outage on '$SERVICE' until $UNTIL. Watch: docker compose logs -f simulator"
