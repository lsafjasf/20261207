// Command server exposes the rebinding engine over a small JSON HTTP API using
// only the Go standard library.
package main

import (
	"flag"
	"log"

	"imagerebind/internal/httpsvc"
	"imagerebind/internal/imagestore"
	"imagerebind/internal/mockmodel"
	"imagerebind/internal/rebind"
	"imagerebind/internal/registry"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data", "data/server", "data directory")
	flag.Parse()

	root := *dataDir
	store, err := registry.NewStore(root + "/registry.json")
	if err != nil {
		log.Fatal(err)
	}
	images, err := imagestore.New(root + "/images")
	if err != nil {
		log.Fatal(err)
	}
	model := mockmodel.NewModel(store.FailurePath())
	engine, err := rebind.New(store, images, model, root+"/outbox")
	if err != nil {
		log.Fatal(err)
	}
	svc := httpsvc.New(engine)
	log.Printf("image rebind service listening on %s (data=%s)", *addr, *dataDir)
	log.Fatal(svc.ListenAndServe(*addr))
}
