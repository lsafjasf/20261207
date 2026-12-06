package main

import (
	"flag"
	"log"
	"net/http"

	"sessionrebuild/internal/rebuild"
)

func main() {
	dir := flag.String("data-dir", "runtime", "root directory for data, index, batches and backups")
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	store, err := rebuild.NewStore(*dir)
	if err != nil {
		log.Fatalf("init store: %v", err)
	}
	srv := rebuild.NewServer(store)
	log.Printf("session index rebuild service listening on %s (data dir %s)", *addr, *dir)
	log.Fatal(http.ListenAndServe(*addr, srv.Handler()))
}
