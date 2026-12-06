package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"datasetreview/internal/httpapi"
	"datasetreview/internal/mockbbox"
	"datasetreview/internal/review"
	"datasetreview/internal/store"
)

func main() {
	dataDir := envOr("DATA_DIR", "data/mock")
	addr := envOr("ADDR", ":8080")

	st, err := store.Open(dataDir)
	if err != nil {
		log.Fatalf("open data store: %v", err)
	}

	bboxProvider := mockbbox.New(st)
	svc := review.New(st, bboxProvider)

	// Cluster duplicate images on boot and persist the assignment.
	clusters := svc.Recluster()
	log.Printf("loaded %d samples, %d duplicate clusters", len(st.Samples()), len(clusters))

	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(svc).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("dataset review service listening on %s (data=%s)", addr, dataDir)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
