package main

import (
	"flag"
	"log"
	"os"

	"redaction-gateway/internal/imaging"
)

func main() {
	output := flag.String("output", "sensitive.png", "path for the generated mock sensitive image")
	flag.Parse()

	data, err := imaging.NewSensitiveFixturePNG()
	if err != nil {
		log.Fatalf("generate fixture: %v", err)
	}
	if err := os.WriteFile(*output, data, 0o644); err != nil {
		log.Fatalf("write fixture: %v", err)
	}
	log.Printf("wrote mock sensitive fixture to %s (%d bytes)", *output, len(data))
}
