// voicetask 是语音留言转任务服务：纯 Go 1.24 标准库实现。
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

	"voicetask/internal/domain"
	"voicetask/internal/httpapi"
	"voicetask/internal/pipeline"
)

func seedContacts() []domain.Contact {
	return []domain.Contact{
		{ID: "c-001", Name: "王敏", Aliases: []string{"王"}, Team: "平台组"},
		{ID: "c-002", Name: "李航", Aliases: []string{"李"}, Team: "数据组"},
		{ID: "c-003", Name: "张磊", Aliases: []string{"张"}, Team: "客户端组"},
		{ID: "c-004", Name: "陈静", Aliases: []string{"陈"}, Team: "质量组"},
		{ID: "c-005", Name: "周强", Aliases: []string{"周"}, Team: "运维组"},
	}
}

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	outDir := flag.String("out", "data/outbox", "JSON delivery directory")
	flag.Parse()

	pipe := pipeline.New(seedContacts(), *outDir)
	server := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(pipe).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		log.Printf("voicetask listening on %s, outbox=%s", *addr, *outDir)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown failed: %v", err)
	}
	log.Print("voicetask stopped")
}
