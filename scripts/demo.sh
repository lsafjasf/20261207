#!/usr/bin/env bash
# End-to-end demo of the SDK deprecation pipeline against the local mock.
set -euo pipefail

cd "$(dirname "$0")/.."

rm -rf runtime

echo "== 1. scan Go 1.24 stdlib usage points and assess upgrade risk =="
go run . scan >/dev/null

echo "== 2. batch by call volume / version / owner; per-batch query output =="
go run . batches

echo "== 3. send notifications and write receipt snapshots =="
go run . notify >/dev/null

echo "== 4. unknown fields are parked for confirmation, never dropped =="
go run . pending

echo "== 5. exception approval retains previous values =="
go run . request-exception \
  -project svc-report \
  -symbol "runtime.SetFinalizer (overuse)" \
  -reason "cleanup migration in progress" >/dev/null
go run . approve \
  -project svc-report \
  -symbol "runtime.SetFinalizer (overuse)" \
  -reason "approved until cleanup GA"

echo "== 6. upgraded callers stop receiving repeat reminders =="
go run . mark-upgraded svc-gateway
go run . notify >/dev/null

echo "== 7. decommission gate blocks on unmigrated projects =="
go run . gate
