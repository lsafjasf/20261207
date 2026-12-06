// Command interestd runs the interest-tag consent service.
package main

import (
	"flag"
	"log"
	"net/http"

	"interest-consent/internal/httpapi"
	"interest-consent/internal/interest"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", "data", "directory for consent-journal.json")
	flag.Parse()

	store, err := interest.NewFileStore(*dataDir)
	if err != nil {
		log.Fatal(err)
	}
	svc, err := interest.NewService(store, interest.SystemClock{})
	if err != nil {
		log.Fatal(err)
	}
	srv := httpapi.New(svc)
	log.Printf("interest consent service listening on %s (journal: %s)",
		*addr, store.Path())
	log.Fatal(http.ListenAndServe(*addr, srv.Routes()))
}
