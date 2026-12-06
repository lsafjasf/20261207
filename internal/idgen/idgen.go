// Package idgen 用标准库 crypto/rand 生成可读的短 ID。
package idgen

import (
	"crypto/rand"
	"encoding/hex"
)

// New 返回带前缀的随机 ID，例如 rev-3f9a2c1b。
func New(prefix string) string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return prefix + "-" + hex.EncodeToString(b)
}
