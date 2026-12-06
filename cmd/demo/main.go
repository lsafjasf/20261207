package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"memorytrace/internal/service"
	"memorytrace/internal/store"
)

type checker struct {
	name   string
	failed int
	checks int
}

func (c *checker) check(label string, condition bool) {
	c.checks++
	if condition {
		fmt.Printf("[PASS] %s\n", label)
		return
	}
	c.failed++
	fmt.Printf("[FAIL] %s\n", label)
}

func (c *checker) report() bool {
	if c.failed == 0 {
		fmt.Printf("DEMO_OK: %s · %d checks, 0 failures\n", c.name, c.checks)
		return true
	}
	fmt.Printf("DEMO_FAILED: %s · %d checks, %d failures\n", c.name, c.checks, c.failed)
	return false
}

func newScenario(root, name string) (*service.Service, *service.MockClock, string, error) {
	dir := filepath.Join(root, name)
	if err := os.RemoveAll(dir); err != nil {
		return nil, nil, "", err
	}
	clock := service.NewMockClock(time.Date(2026, 12, 7, 9, 0, 0, 0, time.FixedZone("CST", 8*3600)))
	svc, err := service.New(clock, store.New(dir))
	if err != nil {
		return nil, nil, "", err
	}
	if _, err := svc.SeedMock(); err != nil {
		return nil, nil, "", err
	}
	return svc, clock, dir, nil
}

func main() {
	dataDir := flag.String("data", "", "demo data root (default: a fresh temporary directory)")
	flag.Parse()
	root := *dataDir
	if root == "" {
		temp, err := os.MkdirTemp("", "memorytrace-demo-*")
		if err != nil {
			fmt.Printf("DEMO_FAILED: create temp dir: %v\n", err)
			os.Exit(1)
		}
		defer os.RemoveAll(temp)
		root = temp
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		fmt.Printf("DEMO_FAILED: create data root: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("demo data root: %s\n", root)
	fmt.Printf("clock: 2026-12-07 09:00 +08:00 (deterministic)\n\n")

	allOK := true
	allOK = runGenerationScenario(root) && allOK
	allOK = runRevocationScenario(root) && allOK
	allOK = runSourceDeletionScenario(root) && allOK
	if !allOK {
		os.Exit(1)
	}
}
