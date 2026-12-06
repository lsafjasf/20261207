// Command vqaserver runs the mock visual-question-answering service.
package main

import (
	"log"
	"net/http"
	"os"

	"vqasvc/internal/archive"
	"vqasvc/internal/region"
	"vqasvc/internal/scene"
	"vqasvc/internal/server"
	"vqasvc/internal/task"
	"vqasvc/internal/vqa"
)

func main() {
	addr := os.Getenv("VQA_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	archiveDir := os.Getenv("VQA_ARCHIVE_DIR")
	if archiveDir == "" {
		archiveDir = "data/archive"
	}
	arc, err := archive.New(archiveDir)
	if err != nil {
		log.Fatalf("archive: %v", err)
	}
	scenes := scene.NewStore()
	regions := region.NewRegistry()
	tasks := task.NewManager(scenes, regions, vqa.NewEngine(), arc)
	srv := server.New(scenes, regions, tasks, arc)
	log.Printf("vqa server listening on %s (archive: %s)", addr, archiveDir)
	log.Fatal(http.ListenAndServe(addr, srv.Handler()))
}
