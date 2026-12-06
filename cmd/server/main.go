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

	"code-routing/internal/domain"
	"code-routing/internal/httpapi"
	"code-routing/internal/mockdata"
	"code-routing/internal/routing"
	"code-routing/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "JSON persistence directory")
	mockDir := flag.String("mock", "mock", "local mock corpus directory")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	corpus, err := mockdata.Load(*mockDir)
	if err != nil {
		logger.Error("load mock corpus", "error", err)
		os.Exit(1)
	}
	st := store.New(*dataDir)
	svc, err := routing.New(st, corpus, domain.SystemClock{})
	if err != nil {
		logger.Error("init service", "error", err)
		os.Exit(1)
	}
	server := httpapi.New(svc, st, logger)

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           server.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("listening", "addr", *addr, "data", *dataDir)
		if err := httpServer.ListenAndServe(); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown", "error", err)
	}
	logger.Info("stopped")
}
