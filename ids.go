package memoryexport

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

func newID(prefix string) string {
	random := make([]byte, 12)
	if _, err := rand.Read(random); err != nil {
		return fmt.Sprintf("%s-%d", prefix, time.Now().UnixNano())
	}
	return prefix + "-" + hex.EncodeToString(random)
}

func cloneStringSlice(values []string) []string {
	if values == nil {
		return nil
	}
	return append([]string(nil), values...)
}

func cloneScopeSlice(values []Scope) []Scope {
	if values == nil {
		return nil
	}
	return append([]Scope(nil), values...)
}

func cloneResourceSlice(values []ResourceKind) []ResourceKind {
	if values == nil {
		return nil
	}
	return append([]ResourceKind(nil), values...)
}
