// Command server runs the local cross-modal search HTTP service.
package main

import (
	"flag"
	"log"
	"net/http"

	"multimodal-search/internal/mock"
	"multimodal-search/internal/server"
	"multimodal-search/internal/service"
)

func main() {
	mockPath := flag.String("mock", "testdata/mock_samples.json", "path to the local mock fixture")
	snapshotsDir := flag.String("snapshots", "snapshots", "directory for JSON snapshots")
	addr := flag.String("addr", ":8080", "HTTP listen address")
	flag.Parse()

	corpus, err := mock.Load(*mockPath)
	if err != nil {
		log.Fatalf("load mock corpus: %v", err)
	}
	svc, err := service.New(corpus, *snapshotsDir)
	if err != nil {
		log.Fatalf("build service: %v", err)
	}

	log.Printf("cross-modal search listening on %s (snapshots: %s)", *addr, *snapshotsDir)
	if err := http.ListenAndServe(*addr, server.NewHandler(svc)); err != nil {
		log.Fatalf("http server: %v", err)
	}
}
