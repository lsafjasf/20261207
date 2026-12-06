GO ?= go
DATA ?= testdata/mock_traces.json
OUT ?= artifacts
ADDR ?= 127.0.0.1:18080

.PHONY: fmt fmt-check vet test race build generate query replay serve verify smoke clean

fmt:
	$(GO) fmt ./...

fmt-check:
	@test -z "$$($(GO) fmt ./...)" || { echo "gofmt differences; run 'make fmt'"; exit 1; }

vet:
	$(GO) vet ./...

test:
	$(GO) test -count=1 ./...

race:
	$(GO) test -race -count=1 ./...

build:
	$(GO) build ./...

# Regenerate every JSON/text artefact under $(OUT) from the local mock.
generate:
	$(GO) run ./cmd/tracechain generate -data $(DATA) -out $(OUT)

# Replayable query output: replay table plus the full timeline report.
replay:
	$(GO) run ./cmd/tracechain replay -data $(DATA)

query:
	$(GO) run ./cmd/tracechain query -data $(DATA)

# Standard-library HTTP service (summary / replay / anomalies / timeline).
serve:
	$(GO) run ./cmd/tracechain serve -addr $(ADDR) -data $(DATA)

verify: fmt-check vet test build generate
	@echo "VERIFY OK"

smoke: build
	bash scripts/smoke.sh

clean:
	rm -f tracechain tracechain-*
