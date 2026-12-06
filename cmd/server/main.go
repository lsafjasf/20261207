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

	memoryexport "example.com/memoryexport"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	seed := flag.Bool("seed", true, "seed the local mock tenant on startup")
	flag.Parse()

	service := memoryexport.NewService()
	if *seed {
		if err := service.SeedMock(memoryexport.MockTenantID); err != nil {
			log.Fatalf("seed local mock: %v", err)
		}
	}
	server := &http.Server{
		Addr:              *addr,
		Handler:           memoryexport.NewHandler(service),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-shutdown
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}()

	log.Printf("memoryexport listening on %s", *addr)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
