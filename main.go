// Command ocrfix runs the OCR correction service. It depends only on the Go
// 1.24 standard library: character corrections propagate versions along text
// fragments, mark affected summaries/tables/citations with diagnostics, and
// archive deduplicated history, locked values and failed retries as JSON.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"

	"ocrfix/internal/confusable"
	"ocrfix/internal/engine"
	"ocrfix/internal/httpapi"
	"ocrfix/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	dataDir := flag.String("data", "data", "directory for JSON archives")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	st, err := store.New(*dataDir)
	if err != nil {
		logger.Error("store init failed", "error", err)
		os.Exit(1)
	}
	conf := confusable.New()
	eng := engine.New(st, conf)
	server := httpapi.New(eng, conf, logger)

	logger.Info("ocrfix listening", "addr", *addr, "data", *dataDir)
	if err := http.ListenAndServe(*addr, server.Routes()); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
