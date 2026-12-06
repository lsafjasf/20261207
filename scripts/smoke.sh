#!/usr/bin/env bash
# HTTP smoke test: build, start the service, exercise the query endpoints.
set -euo pipefail

cd "$(dirname "$0")/.."
GO="${GO:-go}"
PORT="${PORT:-18080}"
BIN="$(mktemp -d)/tracechain"

"$GO" build -o "$BIN" ./cmd/tracechain
"$BIN" serve -addr "127.0.0.1:${PORT}" -data testdata/mock_traces.json >/tmp/tracechain-smoke.log 2>&1 &
PID=$!
trap 'kill "$PID" 2>/dev/null || true' EXIT

for _ in $(seq 1 40); do
  if curl -fsS "http://127.0.0.1:${PORT}/healthz" >/dev/null 2>&1; then
    break
  fi
  sleep 0.25
done

TMPDIR_CHECK="$(mktemp -d)"
check_contains() {
  local path="$1" needle="$2" file="${TMPDIR_CHECK}/body"
  curl -fsS -o "$file" "http://127.0.0.1:${PORT}${path}"
  grep -q "$needle" "$file"
}
check_contains /healthz '"status": "ok"'
check_contains /api/summary '"spans": 20'
check_contains /api/replay/steps '"totalSteps": 24'
check_contains /api/anomalies '"issueCount": 13'
check_contains /api/identifiers '"totalIdentifierObservations": 68'
check_contains "/api/traces/TRACE-ORDER-01/timeline" 'trace-order-01'
code="$(curl -s -o "${TMPDIR_CHECK}/404" -w '%{http_code}' "http://127.0.0.1:${PORT}/api/traces/nope/timeline")"
if [ "$code" = "404" ]; then
  echo "smoke: 404 handled"
else
  echo "smoke: expected 404 for unknown trace" >&2
  exit 1
fi

echo "SMOKE OK (port ${PORT})"
