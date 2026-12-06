.PHONY: all fmt vet test race build demo server clean

all: build

fmt:
	gofmt -w cmd internal

vet:
	go vet ./...

test:
	go test -count=1 ./...

race:
	go test -race -count=1 ./...

build:
	go build ./...

demo:
	go run ./cmd/demo

server:
	go run ./cmd/server -addr :8080 -data ./data

clean:
	go clean ./...
