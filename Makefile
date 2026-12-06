.PHONY: all fmt vet test race build demo serve clean

GO ?= go

all: build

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

demo:
	$(GO) run . demo

serve:
	$(GO) run . serve -addr :8080

analyze-bar:
	$(GO) run . analyze -mock bar-high

clean:
	$(GO) clean ./...
	rm -f chartread
