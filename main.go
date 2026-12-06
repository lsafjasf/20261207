// Command chartread 是图表截图读数与结论服务的入口：
//
//	chartread demo              运行完整剧情与不变量断言，写出 JSON 产物
//	chartread serve [-addr :8080]  初始化剧情数据并启动 HTTP 服务
//	chartread analyze -mock bar-high  对单个本地 mock 图表输出读数 JSON
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net/http"
	"os"

	"github.com/lsafjasf/20261207/internal/httpapi"
	"github.com/lsafjasf/20261207/internal/service"
	"github.com/lsafjasf/20261207/internal/workflow"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "demo":
		runDemo(os.Args[2:])
	case "serve":
		runServe(os.Args[2:])
	case "analyze":
		runAnalyze(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "未知子命令: %s\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, `chartread — 图表截图转结论（数据 / 坐标 / 视觉估算三层分离，Go 1.24 标准库）

用法:
  go run . demo [-data data] [-out artifacts]
  go run . serve [-addr :8080] [-data data] [-out artifacts]
  go run . analyze -mock bar-high [-data data] [-shots artifacts/screenshots]

mock 图表: bar-high bar-v2 bar-low line-high line-low bar-occluded bar-broken
HTTP 接口见 README.md。`)
}

func runDemo(args []string) {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	dataDir := fs.String("data", "data", "JSON 状态目录")
	outDir := fs.String("out", "artifacts", "产物与截图目录")
	_ = fs.Parse(args)

	result, err := workflow.RunDemo(*dataDir, *outDir)
	if err != nil {
		log.Fatalf("演练失败: %v", err)
	}
	passed := 0
	for _, c := range result.Checks {
		mark := "PASS"
		if !c.OK {
			mark = "FAIL"
		} else {
			passed++
		}
		fmt.Printf("[%s] %s", mark, c.Name)
		if c.Detail != "" && !c.OK {
			fmt.Printf(" — %s", c.Detail)
		}
		fmt.Println()
	}
	fmt.Printf("\n断言 %d/%d 通过；完整产物 -> %s\n", passed, len(result.Checks), result.ArtifactPath)
	fmt.Printf("JSON 状态目录 -> %s（versions/regions/calibrations/interpretations/reports）\n", result.DataDir)
	if !result.AllPassed() {
		os.Exit(1)
	}
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", ":8080", "HTTP 监听地址")
	dataDir := fs.String("data", "data", "JSON 状态目录")
	outDir := fs.String("out", "artifacts", "演练产物目录")
	_ = fs.Parse(args)

	result, err := workflow.RunDemo(*dataDir, *outDir)
	if err != nil {
		log.Fatalf("初始化剧情失败: %v", err)
	}
	passed := 0
	for _, c := range result.Checks {
		if c.OK {
			passed++
		} else {
			slog.Error("演练断言未通过", "check", c.Name, "detail", c.Detail)
		}
	}
	slog.Info("剧情数据已就绪", "checks", fmt.Sprintf("%d/%d", passed, len(result.Checks)), "data", *dataDir)

	srv := httpapi.New(result.Svc)
	slog.Info("chartread HTTP 服务启动", "addr", *addr, "endpoints", "GET /api/health, GET /api/charts, POST /api/charts/{mockID}/analyze")
	if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
		log.Fatal(err)
	}
}

func runAnalyze(args []string) {
	fs := flag.NewFlagSet("analyze", flag.ExitOnError)
	mockID := fs.String("mock", "", "本地 mock 图表 ID")
	versionID := fs.String("version", "", "已登记截图版本 ID（与 -mock 二选一）")
	dataDir := fs.String("data", "data", "JSON 状态目录")
	shotDir := fs.String("shots", "artifacts/screenshots", "截图目录")
	_ = fs.Parse(args)

	svc, err := service.New(*dataDir, *shotDir)
	if err != nil {
		log.Fatalf("初始化服务: %v", err)
	}
	var envelope any
	if *versionID != "" {
		rep, err := svc.AnalyzeVersion(*versionID)
		if err != nil {
			log.Fatalf("分析版本失败: %v", err)
		}
		envelope = rep
	} else if *mockID != "" {
		rep, v, err := svc.AnalyzeMock(*mockID)
		if err != nil {
			log.Fatalf("分析 mock 失败: %v", err)
		}
		envelope = map[string]any{"version": v, "report": rep}
	} else {
		fs.Usage()
		os.Exit(2)
	}
	payload, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(payload))
}
