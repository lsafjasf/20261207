package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"notescribe/internal/httpapi"
	"notescribe/internal/recognize"
	"notescribe/internal/service"
	"notescribe/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", filepath.Join(".", "data"), "JSON data directory")
	flag.Parse()

	if env := os.Getenv("NOTESCRIBE_DATA"); env != "" {
		*dataDir = env
	}
	st, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	svc := service.New(st, recognize.NewEngine())
	server := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(svc).Handler(),
		ReadHeaderTimeout: 5_000_000_000,
	}
	log.Printf("notescribe listening on %s, data=%s", *addr, *dataDir)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}
