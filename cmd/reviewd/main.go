package main

import (
	"flag"
	"log"
	"net/http"

	"reviewd/internal/review"
)

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	data := flag.String("data", "reviewd.json", "path to the JSON state file")
	flag.Parse()

	store, err := review.OpenStore(*data)
	if err != nil {
		log.Fatalf("open store: %v", err)
	}
	svc := review.NewService(store)
	log.Printf("reviewd listening on %s, state in %s", *addr, *data)
	log.Fatal(http.ListenAndServe(*addr, review.NewHandler(svc)))
}
