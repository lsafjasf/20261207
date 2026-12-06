package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"ownershipsvc/internal/httpapi"
	"ownershipsvc/internal/ownership"
)

type fakeClock struct{ offset time.Duration }

func (c fakeClock) Now() time.Time { return time.Now().UTC().Add(c.offset) }

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	mockDir := flag.String("mock", "mock", "directory of local mock JSON data")
	dataDir := flag.String("data", "data", "directory for versioned JSON state")
	clockOffset := flag.Duration("clock-offset", 0, "offset the service clock (e.g. 2h for expiry simulation)")
	flag.Parse()

	var clock ownership.Clock = ownership.SystemClock{}
	if *clockOffset != 0 {
		clock = fakeClock{offset: *clockOffset}
	}
	svc := ownership.NewService(*mockDir, *dataDir, clock)
	server := &http.Server{
		Addr:    *addr,
		Handler: httpapi.New(svc).Handler(),
	}
	log.Printf("ownership service listening on %s (mock=%s data=%s)", *addr, *mockDir, *dataDir)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
