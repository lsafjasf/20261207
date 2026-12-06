package main

import (
	"flag"
	"log"
	"net/http"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	statePath := flag.String("state", "data/state.json", "path to the JSON state file")
	dropDir := flag.String("drop-dir", "data/deliveries", "directory for delivered chart JSON files")
	flag.Parse()

	store, err := NewStore(*statePath, *dropDir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	handler := NewServer(store)
	log.Printf("chartguard listening on %s (state=%s, deliveries=%s)", *addr, *statePath, *dropDir)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatal(err)
	}
}
