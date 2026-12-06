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

	"memoryreview/internal/httpapi"
	"memoryreview/internal/service"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory for state.json and archive.json")
	mockFile := flag.String("mock-file", "", "optional local fuzzy preference JSON fixture")
	flag.Parse()

	svc, err := service.New(*dataDir, service.WithMockFile(*mockFile))
	if err != nil {
		log.Fatalf("initialize memory review service: %v", err)
	}
	handler := httpapi.New(svc).Handler()
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("graceful shutdown: %v", err)
		}
	}()

	statePath, archivePath := svc.DataPaths()
	log.Printf("memory review listening on %s (state=%s archive=%s)", *addr, statePath, archivePath)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
}
