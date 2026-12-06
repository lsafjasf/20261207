// serverd 是说话人锚点系统的纯标准库 HTTP 服务。
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"speakerdesk/internal/httpapi"
	"speakerdesk/internal/seed"
	"speakerdesk/internal/service"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "状态与修订 JSON 的目录")
	withSeed := flag.Bool("seed", false, "启动时写入演示会议数据（空目录才生效）")
	flag.Parse()

	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		log.Fatalf("创建数据目录失败: %v", err)
	}
	cfg := service.Config{
		StatePath:     filepath.Join(*dataDir, "state.json"),
		RevisionsPath: filepath.Join(*dataDir, "revisions.json"),
		DefaultTTL:    30 * time.Second,
	}
	svc, err := service.New(cfg)
	if err != nil {
		log.Fatalf("初始化服务失败: %v", err)
	}
	if *withSeed {
		if err := seed.Load(svc); err != nil {
			log.Fatalf("写入种子数据失败: %v", err)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go runLeaseJanitor(ctx, svc)

	srv := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(svc),
		ReadHeaderTimeout: 5 * time.Second,
	}
	go func() {
		log.Printf("speakerdesk 监听 %s（状态: %s，修订: %s）", *addr, cfg.StatePath, cfg.RevisionsPath)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("HTTP 服务失败: %v", err)
		}
	}()
	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("优雅关闭失败: %v", err)
	}
}

// runLeaseJanitor 每秒清理过期租约。
func runLeaseJanitor(ctx context.Context, svc *service.Service) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if expired, err := svc.ExpireLeases(); err != nil {
				log.Printf("租约清理失败: %v", err)
			} else if len(expired) > 0 {
				log.Printf("过期租约 %d 条", len(expired))
			}
		}
	}
}
