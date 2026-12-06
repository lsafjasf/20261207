#!/usr/bin/env bash
# 端到端冒烟脚本：启动带种子数据的服务，走完候选、检查点、租约、改派、回滚。
set -euo pipefail

ADDR="${ADDR:-127.0.0.1:18099}"
DATA="$(mktemp -d)"
BASE="http://$ADDR"

go run ./cmd/serverd -addr "$ADDR" -data "$DATA" -seed &
SRV=$!
trap 'kill $SRV 2>/dev/null || true' EXIT
sleep 1

curl -s "$BASE/health"; echo
curl -s "$BASE/api/utterances"

CP=$(curl -s -X POST "$BASE/api/checkpoints" -d '{"reason":"demo"}' |
	python3 -c "import json,sys;print(json.load(sys.stdin)['id'])")
LEASE=$(curl -s -X POST "$BASE/api/leases" \
	-d '{"resourceId":"utterance:u1","holder":"alice","ttlSeconds":120}' |
	python3 -c "import json,sys;print(json.load(sys.stdin)['id'])")

curl -s -X POST "$BASE/api/utterances/u1/reassign" -d "{
	\"speakerId\":\"sp-alice\",\"leaseId\":\"$LEASE\",\"holder\":\"alice\",
	\"checkpointId\":\"$CP\",\"reason\":\"人工确认\",\"source\":\"manual\"}"
echo
curl -s "$BASE/api/revisions"
curl -s "$BASE/api/summaries"
curl -s -X POST "$BASE/api/checkpoints/$CP/restore" \
	-d '{"actor":"alice","reason":"撤销"}'
echo
