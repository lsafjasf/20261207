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

	"memorytrace/internal/httpapi"
	"memorytrace/internal/service"
	"memorytrace/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "directory for the atomic JSON state file")
	seed := flag.Bool("seed", true, "seed the deterministic local mock when state is empty")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	svc, err := service.New(service.RealClock{}, store.New(*dataDir))
	if err != nil {
		logger.Error("load service", "err", err)
		os.Exit(1)
	}
	if *seed {
		added, err := svc.SeedMock()
		if err != nil {
			logger.Error("seed mock", "err", err)
			os.Exit(1)
		}
		logger.Info("mock ready", "items_added", added, "state", svc.StatePath())
	}

	httpServer := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(svc).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()
	logger.Info("listening", "addr", *addr, "data", *dataDir)
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("serve", "err", err)
		os.Exit(1)
	}
}
