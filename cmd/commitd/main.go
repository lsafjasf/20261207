package main

import (
	"flag"
	"log"
	"net/http"

	"commitd/internal/commit"
	"commitd/internal/httpapi"
	"commitd/internal/mocksummary"
	"commitd/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	data := flag.String("data", "data", "directory for JSON state files")
	flag.Parse()

	st, err := store.New(*data)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	svc, err := commit.NewService(st, mocksummary.New())
	if err != nil {
		log.Fatalf("build service: %v", err)
	}

	log.Printf("commitd listening on %s, state in %s", *addr, *data)
	log.Fatal(http.ListenAndServe(*addr, httpapi.New(svc).Handler()))
}
