package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := flag.String("addr", envOr("STEPSNAP_ADDR", "127.0.0.1:8080"), "local listen address")
	dataDir := flag.String("data", envOr("STEPSNAP_DATA", "data"), "local data directory")
	flag.Parse()

	app, err := NewApp(*dataDir)
	if err != nil {
		log.Fatalf("start stepsnap: %v", err)
	}
	server := &http.Server{
		Addr:              *addr,
		Handler:           app.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}
	log.Printf("Stepsnap listening on http://%s (data: %s)", *addr, *dataDir)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
