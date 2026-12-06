// Command memoryd runs the memory-merge HTTP service. It serves the JSON API
// over net/http with Go 1.24 method-pattern routing and persists all ledgers
// under -data-dir as JSON files.
package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"memorymerge/internal/httpapi"
	"memorymerge/internal/memory"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")
	dataDir := flag.String("data-dir", "data", "JSON 台账目录")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	svc, err := memory.New(memory.Config{DataDir: *dataDir})
	if err != nil {
		logger.Error("初始化记忆服务失败", "err", err)
		os.Exit(1)
	}
	server := httpapi.NewServer(svc, *addr)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := server.Run(); err != nil && err != http.ErrServerClosed {
			logger.Error("HTTP 服务异常退出", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	logger.Info("收到退出信号，开始优雅关闭")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("优雅关闭失败", "err", err)
		os.Exit(1)
	}
	logger.Info("已关闭")
}
