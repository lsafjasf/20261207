// Command serverd 启动变异测试分诊 HTTP 服务。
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

	"mutriage/internal/httpapi"
	"mutriage/internal/mockassert"
	"mutriage/internal/seed"
	"mutriage/internal/service"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "HTTP 监听地址")
	dataDir := flag.String("data", "data", "JSON 数据目录")
	withSeed := flag.Bool("seed", false, "首次启动且无状态时写入演示数据")
	flag.Parse()

	logger := log.New(os.Stdout, "serverd ", log.LstdFlags|log.Lmsgprefix)

	mock := mockassert.New(seed.MockScenarios()...)
	svc := service.New(*dataDir, mock).WithClock(seed.Clock())

	found, err := svc.Load()
	if err != nil {
		logger.Fatalf("加载状态失败: %v", err)
	}
	if !found && *withSeed {
		if err := seed.Load(svc); err != nil {
			logger.Fatalf("写入演示数据失败: %v", err)
		}
		if err := svc.Save(); err != nil {
			logger.Fatalf("保存演示状态失败: %v", err)
		}
		logger.Printf("演示数据已写入 %s", *dataDir)
	}

	server := &http.Server{
		Addr:              *addr,
		Handler:           httpapi.New(svc, logger),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Printf("监听 %s", *addr)
		if serveErr := server.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			logger.Fatalf("HTTP 服务失败: %v", serveErr)
		}
	}()

	<-ctx.Done()
	logger.Println("收到关闭信号，正在优雅退出")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Printf("优雅关闭失败: %v", err)
	}
	if err := svc.Save(); err != nil {
		logger.Printf("退出前保存状态失败: %v", err)
	}
}
