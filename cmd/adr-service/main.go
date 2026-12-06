// Command adr-service runs the standard-library-only ADR HTTP service.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"adr-service/internal/adr"
	"adr-service/internal/httpapi"
	"adr-service/internal/mocksummary"
	"adr-service/internal/store"
)

func main() {
	addr := flag.String("addr", envOr("ADR_ADDR", ":8080"), "listen address")
	dataDir := flag.String("data", envOr("ADR_DATA_DIR", "./data"), "JSON data directory")
	flag.Parse()

	st, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("store init: %v", err)
	}
	svc, err := adr.NewService(st, mocksummary.New())
	if err != nil {
		log.Fatalf("service init: %v", err)
	}
	server := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(svc).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("adr-service listening on %s (data: %s)", *addr, *dataDir)
	if err := server.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
