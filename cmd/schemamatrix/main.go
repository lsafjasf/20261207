package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"schemamatrix/internal/app"
	"schemamatrix/internal/httpapi"
)

func main() {
	if err := runCLI(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "schemamatrix: %v\n", err)
		os.Exit(1)
	}
}

func runCLI(args []string) error {
	command := "serve"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command = args[0]
		args = args[1:]
	}
	flags := flag.NewFlagSet("schemamatrix", flag.ContinueOnError)
	fixturesDir := flags.String("fixtures", envOr("SCHEMAMATRIX_FIXTURES", "fixtures"), "contract and observation fixture directory")
	outDir := flags.String("out", envOr("SCHEMAMATRIX_OUT", "artifacts/schema-compat"), "JSON artifact output directory")
	addr := flags.String("addr", envOr("SCHEMAMATRIX_ADDR", "127.0.0.1:8080"), "HTTP listen address")
	if err := flags.Parse(args); err != nil {
		return err
	}

	switch command {
	case "run":
		return runArtifacts(*fixturesDir, *outDir)
	case "serve":
		return serve(*fixturesDir, *addr)
	case "help":
		flags.PrintDefaults()
		return nil
	default:
		return fmt.Errorf("unknown command %q (want run or serve)", command)
	}
}

func runArtifacts(fixturesDir, outDir string) error {
	result, err := app.Run(fixturesDir, outDir)
	if err != nil {
		return err
	}
	fmt.Printf("gate=%s risk=%s snapshot=%s rollback=%s\n",
		result.Report.Gate.Decision,
		result.Report.Gate.RiskLevel,
		result.Snapshot.ID,
		result.Rollback.ID,
	)
	for _, row := range result.Report.Matrix {
		fmt.Printf("version=%s contract=%s kind=%s samples=%d risk=%s status=%s evidence=%d failures=%v\n",
			row.Version,
			row.ContractVersion,
			row.RequestKind,
			row.SampleCount,
			row.RiskLevel,
			row.Status,
			len(row.Evidence),
			row.FailureClientIDs,
		)
	}
	return nil
}

func serve(fixturesDir, addr string) error {
	state, err := app.Load(fixturesDir)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(state.Report, state.History).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errorsCh := make(chan error, 1)
	go func() {
		log.Printf("schemamatrix listening on %s", addr)
		errorsCh <- server.ListenAndServe()
	}()
	select {
	case err := <-errorsCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdownCtx)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
