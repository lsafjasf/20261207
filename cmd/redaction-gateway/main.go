package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"redaction-gateway/internal/httpapi"
	"redaction-gateway/internal/service"
)

func main() {
	dataDir := flag.String("data-dir", "./data", "directory for cases, policies, receipts and images")
	address := flag.String("addr", ":8080", "HTTP listen address")
	flag.Parse()

	application, err := service.New(*dataDir)
	if err != nil {
		log.Fatalf("initialize service: %v", err)
	}
	handler := httpapi.New(application).Handler()
	httpServer := &http.Server{
		Addr:              *address,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	contextBackground, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("image redaction gateway listening on %s (data=%s)", *address, *dataDir)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("HTTP server: %v", err)
		}
	}()

	<-contextBackground.Done()
	log.Println("shutdown signal received")
	shutdownContext, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownContext); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
}
