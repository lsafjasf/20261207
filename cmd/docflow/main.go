package main

import (
	"log"
	"net/http"
	"os"

	"docflow/internal/docflow"
)

func main() {
	addr := env("DOCFLOW_ADDR", ":8080")
	dataDir := env("DOCFLOW_DATA", "data")

	store, err := docflow.NewStore(dataDir)
	if err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	svc := docflow.NewService(store)
	server := docflow.NewServer(svc)

	log.Printf("docflow 监听 %s，数据目录 %s", addr, dataDir)
	if err := http.ListenAndServe(addr, server.Handler()); err != nil {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
