GO ?= $(shell command -v go 2>/dev/null || echo $(HOME)/.local/bin/go)

.PHONY: fmt vet test race build replay verify server smoke clean

fmt:
	$(GO) fmt ./...

vet:
	$(GO) vet ./...

test:
	$(GO) test -count=1 ./...

race:
	$(GO) test -race -count=1 ./...

build:
	$(GO) build ./...

# Runs the deterministic mock narrative: dedup, conflicts, split/merge/
# promote, deleted-session replay rejection, failure + snapshot cross-checks.
replay:
	$(GO) run ./cmd/mockreplay

# One-command acceptance entry used by the local verification script.
verify: fmt vet test replay
	@echo "VERIFY OK"

# Starts the HTTP service on :8080 with JSON ledgers in ./data.
server:
	$(GO) run ./cmd/memoryd -addr :8080 -data-dir ./data

# Quick HTTP smoke against a throwaway data directory.
smoke: build
	bash scripts/smoke.sh

clean:
	rm -f memoryd mockreplay
