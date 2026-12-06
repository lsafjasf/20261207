#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT"

GO_BIN="${GO:-}"
if [[ -z "$GO_BIN" ]]; then
  if [[ -x /home/hj/go124/go/bin/go ]]; then
    GO_BIN=/home/hj/go124/go/bin/go
  else
    GO_BIN=go
  fi
fi

echo "== gofmt =="
"$GO_BIN" fmt ./...

echo "== go vet =="
"$GO_BIN" vet ./...

echo "== go test =="
"$GO_BIN" test -count=1 ./...

echo "== deterministic mock demo =="
"$GO_BIN" run ./cmd/reviewd demo \
  -state data/reviewdedupe.json \
  -snapshot artifacts/review-snapshot.json \
  -report artifacts/mock-demo-report.json

echo "== build server =="
mkdir -p .tmp
"$GO_BIN" build -o .tmp/reviewd ./cmd/reviewd

PORT="${PORT:-18048}"
ADDR="127.0.0.1:${PORT}"
echo "== HTTP smoke on ${ADDR} =="
.tmp/reviewd serve -addr "$ADDR" -data data/reviewdedupe.json &
SERVER_PID=$!
cleanup() { kill "$SERVER_PID" 2>/dev/null || true; wait "$SERVER_PID" 2>/dev/null || true; }
trap cleanup EXIT

for _ in $(seq 1 50); do
  if curl -fsS "http://${ADDR}/healthz" >/dev/null 2>&1; then break; fi
  sleep 0.2
done

curl -fsS "http://${ADDR}/healthz" | jq -e '.status == "ok"' >/dev/null
curl -fsS "http://${ADDR}/api/snapshot" | jq -e '.stats.comments == 2 and .stats.executions == 11 and .stats.anchor_history_records == 5' >/dev/null
curl -fsS "http://${ADDR}/" | grep -q 'reviewdedupe'
curl -fsS -X POST "http://${ADDR}/api/demo/run" -H 'Content-Type: application/json' -d '{}' \
  | jq -e '.stats.comments == 2 and .stats.executions == 11' >/dev/null

echo "demo verification PASS: tests, mock snapshot, HTTP API, embedded console, and replay all succeeded"
