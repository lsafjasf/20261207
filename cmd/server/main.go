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

	"rendercheck/internal/httpapi"
	"rendercheck/internal/rendercheck"
)

func main() {
	address := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory for state and JSON snapshots")
	flag.Parse()

	logger := log.New(os.Stdout, "rendercheck ", log.LstdFlags|log.LUTC)
	engine, err := rendercheck.NewEngine(*dataDir)
	if err != nil {
		logger.Fatalf("initialize engine: %v", err)
	}
	server := &http.Server{
		Addr:              *address,
		Handler:           httpapi.New(engine, logger),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stop
		logger.Println("shutting down")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			logger.Printf("shutdown: %v", err)
		}
	}()

	logger.Printf("listening on %s, data in %s", *address, *dataDir)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Fatalf("listen: %v", err)
	}
}
