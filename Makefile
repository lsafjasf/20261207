.PHONY: test race demo server

test:
	go test ./...

race:
	go test -race ./...

demo:
	go run ./cmd/demo

server:
	go run ./cmd/server -addr :8080 -data data
