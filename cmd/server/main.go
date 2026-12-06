// Command server starts the change-note fact-chain HTTP service.
//
//	go run ./cmd/server -addr :8080 -data data
//
// Only the Go 1.24 standard library is used. On first start (empty data
// directory) the embedded deterministic seed is loaded.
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

	"changenotes/internal/httpapi"
	"changenotes/internal/seed"
	"changenotes/internal/service"
	"changenotes/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "JSON persistence directory")
	flag.Parse()

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	st.RLock()
	empty := len(st.State().Releases) == 0
	st.RUnlock()
	if empty {
		if err := seed.Load(st); err != nil {
			log.Fatalf("load seed: %v", err)
		}
		log.Printf("seed loaded into %s", *dataDir)
	} else {
		log.Printf("reusing existing store at %s", *dataDir)
	}

	svc := service.New(st)
	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(svc).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("change-notes service listening on %s (data=%s)", *addr, *dataDir)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown: %v", err)
	}
	log.Printf("server stopped")
}
