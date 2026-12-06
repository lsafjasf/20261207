#!/usr/bin/env bash
# One-command local acceptance check for the memory-merge service.
# Works with the Go toolchain on PATH (Go 1.24+; the module declares go 1.24).
set -euo pipefail

cd "$(dirname "$0")/.."

if ! command -v go >/dev/null 2>&1; then
  for candidate in "$HOME/.local/bin/go" /home/hj/go124/go/bin/go /usr/local/go/bin/go; do
    if [ -x "$candidate" ]; then
      export PATH="$(dirname "$candidate"):$PATH"
      break
    fi
  done
fi

echo "== go version =="
go version

echo "== gofmt =="
unformatted=$(gofmt -l cmd internal)
if [ -n "$unformatted" ]; then
  echo "gofmt needs formatting:"
  echo "$unformatted"
  exit 1
fi

echo "== go vet =="
go vet ./...

echo "== go test =="
go test -count=1 ./...

echo "== mock replay =="
go run ./cmd/mockreplay

echo "ALL CHECKS PASSED"
