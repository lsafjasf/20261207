#!/usr/bin/env bash
# End-to-end demo for commitd. Starts the server on an ephemeral data
# directory and walks: refresh -> candidates -> segment edit -> review
# -> merge -> verify -> archive. Requires curl and python3.
set -euo pipefail

ADDR="${ADDR:-:18910}"
BASE="http://localhost${ADDR}"
DATA="$(mktemp -d)"
trap 'kill "${SERVER_PID:-0}" 2>/dev/null || true' EXIT

go run ./cmd/commitd -addr "$ADDR" -data "$DATA" &
SERVER_PID=$!

for _ in $(seq 1 50); do
  curl -sf "$BASE/healthz" >/dev/null && break
  sleep 0.1
done

jget() { python3 -c "import json,sys;print(json.load(sys.stdin)$1)"; }

echo "== refresh local mock changes =="
curl -s -X POST "$BASE/changes/refresh" -H 'Content-Type: application/json' \
  -d '{"repo":"app"}' > /tmp/commitd-cu.json
python3 -c "import json;print([(u['id'],u['testStatus'],u.get('tasks')) for u in json.load(open('/tmp/commitd-cu.json'))['changeUnits']])"

echo "== generate candidates (unknown test stays unknown) =="
curl -s -X POST "$BASE/candidates" -H 'Content-Type: application/json' \
  -d '{"changeUnitIds":[["cu-app-01","cu-app-02"],["cu-app-03","cu-app-04"]]}' \
  > /tmp/commitd-cands.json
python3 -c "import json;print([(c['id'],[(t['testName'],t['status']) for t in c['testClaims']]) for c in json.load(open('/tmp/commitd-cands.json'))['candidates']])"

C1=$(jget "['candidates'][0]['id']" < /tmp/commitd-cands.json)
C2=$(jget "['candidates'][1]['id']" < /tmp/commitd-cands.json)

echo "== create proposal and edit one segment (old value retained) =="
curl -s -X POST "$BASE/proposals" -H 'Content-Type: application/json' \
  -d "{\"candidateIds\":[\"$C1\"],\"author\":\"ada\"}" > /tmp/commitd-p1.json
P1=$(jget "['id']" < /tmp/commitd-p1.json)
SEG=$(jget "['segmentOrder'][0]" < /tmp/commitd-p1.json)
curl -s -X PUT "$BASE/proposals/$P1/segments/$SEG" -H 'Content-Type: application/json' \
  -d '{"title":"human subject","body":"human body","editor":"grace"}' >/dev/null
curl -s "$BASE/proposals/$P1/segments/$SEG/history" \
  | python3 -c "import json,sys;print('segment versions:',[(v['version'],v['manual']) for v in json.load(sys.stdin)['versions']])"

echo "== review trail preserves prior value =="
curl -s -X POST "$BASE/proposals/$P1/reviews" -H 'Content-Type: application/json' \
  -d '{"reviewer":"r1","status":"rejected","comment":"needs work"}' >/dev/null
curl -s -X POST "$BASE/proposals/$P1/reviews" -H 'Content-Type: application/json' \
  -d '{"reviewer":"r2","status":"approved"}' >/dev/null

echo "== second proposal, then merge with provenance =="
curl -s -X POST "$BASE/proposals" -H 'Content-Type: application/json' \
  -d "{\"candidateIds\":[\"$C2\"],\"author\":\"ada\"}" > /tmp/commitd-p2.json
P2=$(jget "['id']" < /tmp/commitd-p2.json)
curl -s -X POST "$BASE/proposals/$P2/reviews" -H 'Content-Type: application/json' \
  -d '{"reviewer":"r1","status":"approved"}' >/dev/null
curl -s -X POST "$BASE/merges" -H 'Content-Type: application/json' \
  -d "{\"proposalIds\":[\"$P1\",\"$P2\"]}" > /tmp/commitd-merge.json
M=$(jget "['id']" < /tmp/commitd-merge.json)
python3 -c "import json;m=json.load(open('/tmp/commitd-merge.json'));print('sources:',[(s['proposalId'],s['changeUnitIds']) for s in m['sources']]);print('tests:',[(t['testName'],t['status']) for t in m['testClaims']])"

echo "== verify merged commit against current state =="
curl -s "$BASE/merges/$M/verify"
echo

echo "== archive human versions and review records to JSON =="
curl -s -X POST "$BASE/proposals/$P1/archive" \
  | python3 -c "import json,sys;p=json.load(sys.stdin)['proposals'][0];print('archived:',p['id'],'segment versions:',len(p['segments']['$SEG']['versions']),'review trail:',len(p['reviewTrail']))"
