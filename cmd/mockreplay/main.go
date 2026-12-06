// Command mockreplay runs the deterministic local mock narrative: repeated
// session narration, dedup, conflicts, staged split/merge/promote and the
// deleted-session replay failure, then cross-checks failure records and
// historical snapshots. It exits non-zero when any invariant check fails.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"memorymerge/internal/mock"
)

func main() {
	dataDir := flag.String("data-dir", "data", "JSON 台账数据目录（回放开始时重置其中的台账文件）")
	reportPath := flag.String("report", filepath.Join("out", "replay-report.json"), "JSON 报告输出路径，传空字符串则不写文件")
	asJSON := flag.Bool("json", false, "在 stdout 输出完整 JSON 报告")
	quiet := flag.Bool("quiet", false, "只输出 OK/FAILED 结论行")
	flag.Parse()

	report, err := mock.RunReplay(*dataDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "mock replay 执行失败:", err)
		os.Exit(2)
	}

	if *reportPath != "" {
		if dir := filepath.Dir(*reportPath); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				fmt.Fprintln(os.Stderr, "创建报告目录失败:", err)
				os.Exit(2)
			}
		}
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, "序列化报告失败:", err)
			os.Exit(2)
		}
		if err := os.WriteFile(*reportPath, append(data, '\n'), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "写入报告失败:", err)
			os.Exit(2)
		}
	}

	switch {
	case *asJSON:
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
	case *quiet:
		if report.OK {
			fmt.Println("MOCK REPLAY OK")
		} else {
			fmt.Println("MOCK REPLAY FAILED")
		}
	default:
		printHuman(report, *reportPath)
	}

	if !report.OK {
		os.Exit(1)
	}
}

func printHuman(report *mock.Report, reportPath string) {
	fmt.Printf("场景 %s · 数据目录 %s\n", report.Scenario, report.DataDir)
	passed, failed := 0, 0
	for _, c := range report.Checks {
		mark := "PASS"
		if !c.OK {
			mark = "FAIL"
			failed++
		} else {
			passed++
		}
		fmt.Printf("[%s] %s — %s\n", mark, c.Name, c.Detail)
	}
	fmt.Printf("\n检查合计 %d：通过 %d，失败 %d\n", len(report.Checks), passed, failed)
	fmt.Printf("计数：%+v\n", report.Counts)
	if reportPath != "" {
		fmt.Println("完整报告：" + reportPath)
	}
	if report.OK {
		fmt.Println("MOCK REPLAY OK")
	} else {
		fmt.Println("MOCK REPLAY FAILED")
	}
}
