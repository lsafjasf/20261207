package main

import (
	"fmt"
	"math/rand"
	"strings"
	"syscall"
)

func main() {
	r := rand.New(rand.NewSource(42))
	r.Seed(42)

	title := strings.Title("shard rebalance plan")
	ptr := syscall.StringBytePtr("indexer-queue")

	fmt.Printf("title=%q ptr-nil=%v pick=%d\n", title, ptr == nil, r.Intn(8))
}
