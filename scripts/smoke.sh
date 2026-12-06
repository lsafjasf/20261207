#!/usr/bin/env bash
# Boots memoryd on a random port with a temp data dir, exercises the main
# HTTP flow with curl, and shuts the server down.
set -euo pipefail

cd "$(dirname "$0")/.."

GO_BIN="${GO:-go}"
if ! command -v "$GO_BIN" >/dev/null 2>&1; then
  GO_BIN="$HOME/.local/bin/go"
fi

DATA_DIR="$(mktemp -d)"
PORT="$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.0",0)); print(s.getsockname()[1]); s.close()')"
ADDR="127.0.0.1:${PORT}"

"$GO_BIN" build -o /tmp/memoryd-smoke ./cmd/memoryd

/tmp/memoryd-smoke -addr "$ADDR" -data-dir "$DATA_DIR" >/tmp/memoryd-smoke.log 2>&1 &
SRV_PID=$!
trap 'kill "$SRV_PID" 2>/dev/null || true; rm -rf "$DATA_DIR" /tmp/memoryd-smoke' EXIT

for _ in $(seq 1 50); do
  if curl -fsS "http://${ADDR}/healthz" >/dev/null 2>&1; then break; fi
  sleep 0.1
done

curl -fsS "http://${ADDR}/healthz"
echo

curl -fsS -X POST "http://${ADDR}/v1/ingest" -H 'Content-Type: application/json' -d '{
  "session_id":"smoke-s1","source":"curl","generated_at":"2026-12-07T09:00:00+08:00",
  "items":[{"item_id":"a1","kind":"fact","topic":"go","value":"1.24","text":"服务使用 Go 1.24 标准库","event_at":"2026-12-07T08:50:00+08:00"}]
}'
echo

curl -fsS "http://${ADDR}/v1/memories?kind=fact" | python3 -c 'import json,sys; d=json.load(sys.stdin); assert len(d["memories"])==1, d; print("memories ok:", d["memories"][0]["id"])'

echo "SMOKE OK"
