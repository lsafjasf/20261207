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

	"uid4-0060/internal/httpapi"
	"uid4-0060/internal/release"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	statePath := flag.String("state", "data/state.json", "JSON state file")
	flag.Parse()

	started := time.Now().UTC()
	state, err := release.LoadFile(*statePath)
	if err != nil {
		log.Fatalf("load state: %v", err)
	}
	service, err := release.NewService(
		release.MockCatalog(started),
		state,
		&release.FileStore{Path: *statePath},
	)
	if err != nil {
		log.Fatalf("initialize service: %v", err)
	}

	handler := httpapi.New(service)
	server := &http.Server{
		Addr:              *addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	log.Printf("release notes service listening on %s (state=%s)", *addr, *statePath)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
}
