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

	"handoff-gateway/internal/domain"
	"handoff-gateway/internal/httpapi"
	"handoff-gateway/internal/service"
	"handoff-gateway/internal/store"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	dataDir := flag.String("data-dir", "./data", "directory for JSON records")
	seed := flag.Bool("seed", true, "seed deterministic local mock data")
	shutdownTimeout := flag.Duration("shutdown-timeout", 5*time.Second, "graceful shutdown timeout")
	flag.Parse()

	repository, err := store.Open(*dataDir, domain.RealClock{})
	if err != nil {
		log.Fatalf("open JSON store: %v", err)
	}
	svc := service.New(repository)
	if *seed {
		if err := svc.SeedMockData(); err != nil {
			log.Fatalf("seed mock data: %v", err)
		}
	}

	server := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(svc).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	serverErrors := make(chan error, 1)
	go func() {
		log.Printf("handoff gateway listening on http://%s (data-dir=%s)", *addr, *dataDir)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrors <- err
		}
		close(serverErrors)
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case <-ctx.Done():
		log.Printf("shutdown signal received")
	case err := <-serverErrors:
		if err != nil {
			log.Fatalf("HTTP server failed: %v", err)
		}
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), *shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("graceful shutdown failed: %v", err)
	}
	log.Printf("server stopped")
}
