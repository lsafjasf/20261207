package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"feedback/deckpatch/internal/httpapi"
	"feedback/deckpatch/internal/service"
	"feedback/deckpatch/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory for JSON persistence files")
	deckSeed := flag.String("seed-deck", "testdata/seed/deck.json", "seed deck JSON")
	evidenceSeed := flag.String("seed-evidence", "testdata/seed/evidence.json", "seed evidence JSON")
	leaseTTL := flag.Duration("lease-ttl", 5*time.Minute, "resource lease TTL")
	flag.Parse()

	st, err := store.New(*dataDir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	svc := service.New(st, *leaseTTL)
	if err := svc.Seed(*deckSeed, *evidenceSeed); err != nil {
		log.Fatalf("seed data: %v", err)
	}

	handler := httpapi.New(svc).Routes()
	log.Printf("deck-patch service listening on %s (data=%s)", *addr, *dataDir)
	if err := http.ListenAndServe(*addr, handler); err != nil {
		log.Fatalf("http server: %v", err)
	}
}
