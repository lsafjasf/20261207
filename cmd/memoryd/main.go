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

	"memoryd/internal/httpapi"
	"memoryd/internal/mock"
	"memoryd/internal/service"
	"memoryd/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data", "persistent data directory")
	demo := flag.Bool("demo", false, "run the local mock scenario and exit")
	flag.Parse()

	if *demo {
		if err := runDemo(); err != nil {
			slog.Error("demo failed", "error", err)
			os.Exit(1)
		}
		return
	}

	st, err := store.Open(*dataDir)
	if err != nil {
		slog.Error("open store", "error", err)
		os.Exit(1)
	}
	svc := service.New(st, mock.New())
	api := httpapi.New(svc, mock.New())
	server := &http.Server{
		Addr:              *addr,
		Handler:           api,
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		slog.Info("memoryd listening", "addr", *addr, "data", *dataDir)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.Error("serve", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = server.Shutdown(ctx)
}
