package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"code-routing/internal/domain"
	"code-routing/internal/mockdata"
	"code-routing/internal/routing"
	"code-routing/internal/store"
)

func main() {
	dataDir := flag.String("data", "data/demo", "JSON output directory")
	mockDir := flag.String("mock", "mock", "local mock corpus directory")
	outFile := flag.String("out", "out/demo-result.json", "scenario report path")
	flag.Parse()

	base := time.Date(2026, 12, 7, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	clock := domain.NewFakeClock(base)

	corpus, err := mockdata.Load(*mockDir)
	must(err)
	st := store.New(*dataDir)
	svc, err := routing.New(st, corpus, clock)
	must(err)

	report := runScenario(svc, clock)
	report.DataDir, _ = filepath.Abs(*dataDir)
	report.JSONFiles = st.Paths()

	if err := writeReport(*outFile, report); err != nil {
		fmt.Fprintln(os.Stderr, "write report:", err)
		os.Exit(1)
	}

	fmt.Printf("DEMO %s：%d 项断言，失败 %d 项\n",
		okLabel(report.Failures == 0), report.Total, report.Failures)
	for _, failure := range report.FailureMessages {
		fmt.Println("  FAIL:", failure)
	}
	if report.Failures > 0 {
		os.Exit(1)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func okLabel(ok bool) string {
	if ok {
		return "OK"
	}
	return "FAILED"
}
