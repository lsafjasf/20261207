// Command demo 在不启动 HTTP 的情况下跑通完整分诊流程并打印结果。
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"mutriage/domain"
	"mutriage/internal/mockassert"
	"mutriage/internal/seed"
	"mutriage/internal/service"
)

func main() {
	dataDir := flag.String("data", "data/demo", "JSON 输出目录")
	flag.Parse()

	mock := mockassert.New(seed.MockScenarios()...)
	svc := service.New(*dataDir, mock).WithClock(seed.Clock())
	if err := os.RemoveAll(*dataDir); err != nil {
		fmt.Fprintf(os.Stderr, "清理演示目录失败: %v\n", err)
		os.Exit(1)
	}
	if err := seed.Load(svc); err != nil {
		fmt.Fprintf(os.Stderr, "seed 失败: %v\n", err)
		os.Exit(1)
	}

	// 对一条存活变异完成「校验忽略理由 + 测试版本 -> 归档」。
	record, err := svc.IgnoreTriage("m-limit",
		"限流边界与外层中间件重复，当前迭代不补断言",
		"test-2026.12.01", "qa-bot")
	must(err)
	archived, err := svc.ArchiveIgnore(record.Mutant.ID)
	must(err)

	// 另一条仅超时变异保持 open，演示超时不等于杀死。
	if err := svc.Save(); err != nil {
		fmt.Fprintf(os.Stderr, "保存状态失败: %v\n", err)
		os.Exit(1)
	}

	report := svc.WeakAreas()
	printJSON("薄弱区域报告", report)
	printJSON("已归档忽略记录", []domain.TriageRecord{archived})
	printJSON("未覆盖路径（按文件版本）", svc.AllUncovered())

	archive, found, err := svc.LoadArchive()
	must(err)
	if !found {
		fmt.Fprintln(os.Stderr, "归档文件缺失")
		os.Exit(1)
	}
	fmt.Printf("归档文件含 %d 条记录，位于 %s/triage-archive.json\n",
		len(archive.Records), *dataDir)
}

func printJSON(title string, v any) {
	fmt.Printf("\n== %s ==\n", title)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	must(enc.Encode(v))
}

func must(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误: %v\n", err)
		os.Exit(1)
	}
}
