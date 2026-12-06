#!/usr/bin/env bash
# One-command acceptance check for the tracechain project.
set -euo pipefail

cd "$(dirname "$0")/.."
GO="${GO:-go}"

echo "== gofmt =="
unformatted="$("$GO" fmt ./...)"
if [ -n "$unformatted" ]; then
  echo "files formatted: $unformatted"
fi

echo "== go vet =="
"$GO" vet ./...

echo "== go test =="
"$GO" test -count=1 ./...

echo "== go build =="
"$GO" build ./...

echo "== generate artefacts =="
"$GO" run ./cmd/tracechain generate -data testdata/mock_traces.json -out artifacts

echo "VERIFY OK"
