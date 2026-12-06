// Command server exposes the preference-explainability JSON API over HTTP.
// The -demo flag runs the same end-to-end scenario as cmd/demo and exits.
//
//	go run ./cmd/server -addr 127.0.0.1:8080 -root .
//	go run ./cmd/server -demo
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
	"time"

	prefexplain "prefexplain"
	"prefexplain/internal/demo"
	"prefexplain/internal/httpapi"
	"prefexplain/internal/service"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP listen address")
	root := flag.String("root", ".", "workspace root for snapshot files")
	runDemo := flag.Bool("demo", false, "run the end-to-end scenario instead of serving HTTP")
	flag.Parse()

	if *runDemo {
		report, err := demo.Run(os.Stdout, demo.Options{Root: *root, CleanSnapshots: true})
		if err != nil {
			fmt.Fprintf(os.Stderr, "demo failed: %v\n", err)
			os.Exit(2)
		}
		if report.Fail > 0 {
			os.Exit(1)
		}
		return
	}

	svc := service.New(*root)
	if err := svc.LoadMock(prefexplain.MockRankerJSON); err != nil {
		log.Fatalf("load mock seed: %v", err)
	}
	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(svc).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	go func() {
		log.Printf("prefexplain listening on http://%s (root=%s, api=/api/v1)", *addr, *root)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	}()
	<-stop
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown: %v", err)
	}
}
