// Command demo runs the full change-note scenario against a fresh JSON store
// and prints PASS/FAIL checks for every requirement clause. It is the
// executable specification of the service behavior.
//
//	go run ./cmd/demo                 # fresh temp data dir
//	go run ./cmd/demo -data data       # persist into ./data
package main

import (
	"flag"
	"fmt"
	"os"

	"changenotes/internal/seed"
	"changenotes/internal/service"
	"changenotes/internal/store"
)

type checker struct {
	pass int
	fail int
}

func (c *checker) check(cond bool, name string, detail ...any) {
	if cond {
		c.pass++
		fmt.Printf("[check PASS] %s\n", name)
		return
	}
	c.fail++
	extra := ""
	if len(detail) > 0 {
		extra = fmt.Sprintf(" | detail=%v", detail)
	}
	fmt.Printf("[check FAIL] %s%s\n", name, extra)
}

func main() {
	dataDir := flag.String("data", "", "JSON data directory (default: fresh temp directory)")
	flag.Parse()

	dir := *dataDir
	if dir == "" {
		tmp, err := os.MkdirTemp("", "changenotes-demo-*")
		if err != nil {
			fmt.Fprintf(os.Stderr, "create temp dir: %v\n", err)
			os.Exit(2)
		}
		dir = tmp
		fmt.Printf("[demo] 使用临时数据目录 %s\n", dir)
	} else {
		fmt.Printf("[demo] 使用数据目录 %s\n", dir)
	}

	st, err := store.Open(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "open store: %v\n", err)
		os.Exit(2)
	}
	if err := seed.Load(st); err != nil {
		fmt.Fprintf(os.Stderr, "load seed: %v\n", err)
		os.Exit(2)
	}

	c := &checker{}
	runScenario(service.New(st), c, dir)

	fmt.Printf("\n[demo] checks passed=%d failed=%d\n", c.pass, c.fail)
	if c.fail > 0 {
		fmt.Println("DEMO_FAIL: 存在未通过的不变量")
		os.Exit(1)
	}
	fmt.Println("DEMO_OK: 事实链恢复、版本隔离、调序、去重投递、撤回局部更新、回滚撤销保留全部通过")
}
