// Command server runs the preference-correction impact service over HTTP
// using only the Go 1.24 standard library.
//
// Usage:
//
//	go run ./cmd/server -addr :8080 -data ./data
//
// Then seed the local mock scenario:
//
//	curl -X POST localhost:8080/api/scenario/seed
//	curl -X POST localhost:8080/api/preferences/correct \
//	  -d '{"key":"feed.topic","new_value":"rust","reason":"用户纠正","operator":"u-1001"}'
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/lsafjasf/20261207/internal/engine"
	"github.com/lsafjasf/20261207/internal/httpapi"
	"github.com/lsafjasf/20261207/internal/mock"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory for JSON record files")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	eng, err := engine.New(*dataDir, mock.New(), time.Now)
	if err != nil {
		logger.Error("failed to open store", "error", err)
		os.Exit(1)
	}
	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(eng, logger).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("preference impact service listening", "addr", *addr, "data_dir", *dataDir)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received, draining")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
		}
	case err := <-errCh:
		if err != nil {
			logger.Error("server stopped with error", "error", err)
			os.Exit(1)
		}
	}
}
