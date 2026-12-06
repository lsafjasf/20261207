// Command visualhintwatch 提供截图视觉说明失真复核的本地服务与 CLI。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"

	"visualhintwatch/internal/hints"
	"visualhintwatch/internal/server"
	"visualhintwatch/internal/workflow"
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
	case "export":
		runExport(os.Args[2:])
	case "-h", "--help", "help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: visualhintwatch <demo|serve|export> [flags]")
	fmt.Fprintln(os.Stderr, "  demo   运行完整演练并输出扫描报告与复核 JSON")
	fmt.Fprintln(os.Stderr, "  serve  启动按角色控制的 HTTP 服务")
	fmt.Fprintln(os.Stderr, "  export 仅运行演练并投递复核 JSON")
}

func runDemo(args []string) {
	fs := flag.NewFlagSet("demo", flag.ExitOnError)
	reportPath := fs.String("report", "artifacts/scan-report.json", "扫描报告输出路径")
	reviewPath := fs.String("review", "artifacts/visual-hint-review.json", "复核结果输出路径")
	_ = fs.Parse(args)

	result := workflow.RunDemo()
	writeJSONFile(*reportPath, result.Report)
	if err := result.Store.Export(hints.RoleAdmin, *reviewPath); err != nil {
		log.Fatalf("export review: %v", err)
	}

	fmt.Printf("scan report  -> %s\n", *reportPath)
	fmt.Printf("review file  -> %s\n", *reviewPath)
	printSummary(result)
}

func runExport(args []string) {
	fs := flag.NewFlagSet("export", flag.ExitOnError)
	reviewPath := fs.String("out", "artifacts/visual-hint-review.json", "复核结果输出路径")
	_ = fs.Parse(args)

	result := workflow.RunDemo()
	if err := result.Store.Export(hints.RoleAdmin, *reviewPath); err != nil {
		log.Fatalf("export review: %v", err)
	}
	fmt.Printf("review file exported -> %s\n", *reviewPath)
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", ":8080", "HTTP 监听地址")
	reviewPath := fs.String("review", "artifacts/visual-hint-review.json", "启动时投递的复核结果路径")
	_ = fs.Parse(args)

	result := workflow.RunDemo()
	if err := result.Store.Export(hints.RoleAdmin, *reviewPath); err != nil {
		log.Fatalf("initial export: %v", err)
	}

	srv := server.New(result.Store, &result.Report)
	log.Printf("visual hint watch listening on %s (role header: X-Role=viewer|reviewer|admin)", *addr)
	if err := http.ListenAndServe(*addr, srv.Mux); err != nil {
		log.Fatal(err)
	}
}

func printSummary(result workflow.Result) {
	s := result.Report.Summary
	fmt.Printf("regions: total=%d changed=%d color=%d structure=%d both=%d\n",
		s.RegionsTotal, s.RegionsChanged, s.ColorChanges, s.StructureChanges, s.BothChanges)
	for _, d := range result.Store.Decisions() {
		fmt.Printf("decision %s %-7s %-20s -> %s\n", d.ID, d.Type, d.HintID, d.Outcome)
	}
}

func writeJSONFile(path string, v any) {
	payload, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		log.Fatalf("marshal %s: %v", path, err)
	}
	if err := os.MkdirAll(dirOf(path), 0o755); err != nil {
		log.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, payload, 0o644); err != nil {
		log.Fatalf("write %s: %v", path, err)
	}
}

func dirOf(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			return path[:i]
		}
	}
	return "."
}
