#!/usr/bin/env bash
# End-to-end demonstration of the skeleton generator guardrails.
# Produces evidence under artifacts/ and never touches files outside the
# configured target directory.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

PORT="${SKEL_PORT:-18099}"
CONFIG="${SKEL_CONFIG:-examples/config.json}"

echo "== build =="
go build -o bin/skel ./cmd/skel

echo "== validate config, versions and permission boundary =="
bin/skel validate -config "$CONFIG"

echo "== start local loopback mock source =="
bin/skel mock -addr "127.0.0.1:${PORT}" -state artifacts/mock-state.txt &
MOCK_PID=$!
trap 'kill "${MOCK_PID}" 2>/dev/null || true' EXIT
sleep 0.5

echo "== dry-run snapshot (no target writes) =="
bin/skel plan -config "$CONFIG" -out artifacts/plan-snapshot.json

echo "== apply with build verification =="
bin/skel apply -config "$CONFIG"

echo "== modified target file blocks overwrite =="
printf '\n# local edit\n' >> generated/hello-svc/config.yaml
if bin/skel plan -config "$CONFIG"; then
  echo "ERROR: expected blocked plan" >&2
  exit 1
fi

echo "== simulated partial failure rolls back new files =="
bin/skel rollback -config "$CONFIG"
find generated -mindepth 1 -delete 2>/dev/null || true
SKELGEN_SIMULATE_FAIL_AFTER=2 bin/skel apply -config "$CONFIG" && exit 1 || true
if find generated/hello-svc -mindepth 1 -print -quit 2>/dev/null | grep -q .; then
  echo "ERROR: rollback left files behind" >&2
  exit 1
fi

echo "== successful re-apply then manifest rollback =="
bin/skel apply -config "$CONFIG"
bin/skel rollback -config "$CONFIG"

echo "== demo finished; evidence in artifacts/ =="
