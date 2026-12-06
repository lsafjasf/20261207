package main

import (
	"cmp"
	"log"
	"net/http"
	"os"
)

func main() {
	storePath := cmp.Or(os.Getenv("PREFMEM_STORE"), "data/store.json")
	adminToken := cmp.Or(os.Getenv("PREFMEM_ADMIN_TOKEN"), "dev-admin-token")
	addr := cmp.Or(os.Getenv("PREFMEM_ADDR"), ":8080")

	repo, err := openRepository(storePath)
	if err != nil {
		log.Fatalf("打开存储失败: %v", err)
	}
	srv := &server{repo: repo, adminToken: adminToken}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /memories", srv.handleCreateMemory)
	mux.HandleFunc("GET /memories", srv.handleListMemories)
	mux.HandleFunc("GET /candidates", srv.handleListCandidates)
	mux.HandleFunc("POST /candidates/{id}/confirm", srv.handleConfirmCandidate)
	mux.HandleFunc("POST /candidates/{id}/reject", srv.handleRejectCandidate)
	mux.HandleFunc("PUT /translations/{id}", srv.handleUpdateTranslation)
	mux.HandleFunc("GET /compare", srv.requirePermission(srv.handleCompare))
	mux.HandleFunc("GET /conflicts", srv.handleListConflicts)
	mux.HandleFunc("GET /receipts", srv.handleListReceipts)

	log.Printf("跨语言偏好记忆服务监听 %s，存储文件 %s", addr, storePath)
	log.Fatal(http.ListenAndServe(addr, mux))
}
