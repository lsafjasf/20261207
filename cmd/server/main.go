package main

import (
	"flag"
	"log"
	"net/http"

	"nlqsql/internal/api"
	"nlqsql/internal/audit"
	"nlqsql/internal/catalog"
	"nlqsql/internal/service"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "JSON artifact directory")
	flag.Parse()

	store := catalog.New(catalog.Fixture())
	auditor := audit.New(*dataDir)
	svc := service.New(store, auditor)

	mux := http.NewServeMux()
	api.New(svc).Routes(mux)

	log.Printf("nlqsql governance service listening on %s (artifacts: %s)", *addr, *dataDir)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		log.Fatal(err)
	}
}
