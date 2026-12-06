// Command preferences runs the Go 1.24 standard-library preference
// service. All persistence uses local files; no third-party modules.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"

	"prefservice/internal/prefservice"
)

func main() {
	addr := flag.String("addr", envOrDefault("PREF_ADDR", ":8080"), "listen address")
	archivePath := flag.String("archive", envOrDefault("PREF_ARCHIVE", "data/archive.json"), "conflict archive JSON file")
	regionMock := flag.String("regions", envOrDefault("PREF_REGIONS", "mock/regions.json"), "regional expression mock JSON")
	flag.Parse()

	service, err := prefservice.NewService(*archivePath, *regionMock)
	if err != nil {
		log.Fatalf("init service: %v", err)
	}

	log.Printf("preference service listening on %s (archive=%s)", *addr, *archivePath)
	if err := http.ListenAndServe(*addr, service.Handler()); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
