// Package snapshot persists receipts together with their query results as
// atomic JSON files.
package snapshot

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// EnsureDir creates the snapshot directory when it does not yet exist.
func EnsureDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create snapshot directory: %w", err)
	}
	return nil
}

// SearchPath returns the snapshot path for a search receipt.
func SearchPath(dir, queryID string, at time.Time) string {
	return filepath.Join(dir, "search_"+stamp(at)+"_"+sanitize(queryID)+".json")
}

// DeletePath returns the snapshot path for a deletion receipt.
func DeletePath(dir, deleteID string, at time.Time) string {
	return filepath.Join(dir, "delete_"+stamp(at)+"_"+sanitize(deleteID)+".json")
}

// WriteAtomic writes value as indented JSON via a temp file plus rename, so a
// reader never observes a partially written snapshot.
func WriteAtomic(path string, value any) error {
	payload, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return fmt.Errorf("encode snapshot: %w", err)
	}
	payload = append(payload, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-snapshot-*")
	if err != nil {
		return fmt.Errorf("create temp snapshot: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		return fmt.Errorf("write snapshot: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close snapshot: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("finalize snapshot: %w", err)
	}
	return nil
}

func stamp(at time.Time) string {
	return at.UTC().Format("20060102T150405.000000000Z")
}

func sanitize(name string) string {
	name = strings.ReplaceAll(name, ":", "_")
	name = strings.ReplaceAll(name, string(os.PathSeparator), "_")
	return name
}
