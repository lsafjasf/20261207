package main

import (
	"fmt"
	"os"
	"runtime"
)

type cacheEntry struct {
	value string
}

func main() {
	entry := &cacheEntry{value: "daily-ledger"}
	runtime.SetFinalizer(entry, func(e *cacheEntry) {
		fmt.Println("evicting", e.value)
	})

	f, err := os.Open("reports/2026-12.csv")
	if err != nil {
		panic(err)
	}
	defer f.Close()

	if _, err := f.Seek(0, os.SEEK_SET); err != nil {
		panic(err)
	}
	fmt.Println("report ready")
}
