// Command memshield runs the field- and caller-level memory masking service
// using only the Go 1.24 standard library.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"memshield/internal/audit"
	"memshield/internal/logx"
	"memshield/internal/mask"
	"memshield/internal/memory"
	"memshield/internal/service"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", "./data", "directory for JSON audit and log files")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	now := time.Now

	if err := os.MkdirAll(*dataDir, 0o750); err != nil {
		logger.Error("cannot create data directory", "error", err)
		os.Exit(1)
	}
	secureLog, err := logx.NewLogger(*dataDir, now)
	if err != nil {
		logger.Error("cannot open secure log", "error", err)
		os.Exit(1)
	}
	recorder, err := audit.NewRecorder(*dataDir, now)
	if err != nil {
		logger.Error("cannot open audit recorder", "error", err)
		os.Exit(1)
	}

	serverSecret := make([]byte, 32)
	if _, err := rand.Read(serverSecret); err != nil {
		logger.Error("cannot generate server secret", "error", err)
		os.Exit(1)
	}

	directory := mask.NewDirectory([]mask.Caller{
		{ID: "support-1", Level: mask.LevelSupport},
		{ID: "admin-1", Level: mask.LevelAdmin},
	})

	srv := service.New(service.Config{
		Store:        memory.NewStore(),
		Masker:       mask.New(),
		Directory:    directory,
		SecureLog:    secureLog,
		Audit:        recorder,
		ServerSecret: serverSecret,
		Logger:       logger,
		Now:          now,
	})

	httpServer := &http.Server{Addr: *addr, Handler: srv, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		logger.Info("memshield listening", "addr", *addr, "data", *dataDir)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
	logger.Info("memshield stopped")
}
