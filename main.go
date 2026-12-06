package main

import (
	"flag"
	"log"
	"net/http"
	"os"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", "data", "directory for legend.json and runs.json")
	flag.Parse()

	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		log.Fatal(err)
	}
	store := NewStore(*dataDir)
	if err := store.Load(); err != nil {
		log.Fatal(err)
	}
	srv := &server{store: store, detector: MockDetector{}}
	log.Printf("floorplan legend service listening on %s (data: %s)", *addr, *dataDir)
	log.Fatal(http.ListenAndServe(*addr, srv.routes()))
}
