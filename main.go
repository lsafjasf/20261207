package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"time"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", "data", "directory for JSON persistence")
	withMock := flag.Bool("mock", true, "load local cross-language mock corpus")
	flag.Parse()

	runID := time.Now().UTC().Format("20060102T150405Z")
	ix := NewIndex(runID)
	store, err := NewStore(*dataDir, runID)
	if err != nil {
		log.Fatalf("store: %v", err)
	}
	if *withMock {
		for _, f := range MockCorpus() {
			ix.IndexFile(f.Repo, f.Path, f.Content)
		}
		log.Printf("loaded %d mock files", len(MockCorpus()))
	}
	srv := NewServer(ix, store, runID)
	fmt.Printf("semsearch run=%s listening on %s\n", runID, *addr)
	log.Fatal(http.ListenAndServe(*addr, srv.handler()))
}
