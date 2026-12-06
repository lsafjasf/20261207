// Package snapshot writes immutable JSON result snapshots under
// snapshots/<tenant>/ and provides privacy scans over the produced files.
package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"prefexplain/internal/domain"
)

const SchemaV1 = "pref-explain-snapshot/v1"

// FileName builds the canonical snapshot file name:
//
//	snap-<utc compact second>-preference-<actionSlug>-<prefID>-<hash6>.json
func FileName(now time.Time, actionSlug, preferenceID string, content []byte) string {
	sum := sha256.Sum256(content)
	hash6 := hex.EncodeToString(sum[:])[:6]
	return fmt.Sprintf("snap-%s-preference-%s-%s-%s.json",
		now.UTC().Format("20060102t150405z"), actionSlug, preferenceID, hash6)
}

// MarshalEnvelope renders the indented snapshot document and returns the
// bytes that are hashed and written.
func MarshalEnvelope(env domain.SnapshotEnvelope) ([]byte, error) {
	if env.Schema == "" {
		env.Schema = SchemaV1
	}
	return json.MarshalIndent(env, "", "  ")
}

// Write persists env as a JSON snapshot inside dir/<tenant>. It returns the
// absolute file path, the relative display path (relative to root) and the
// six-hex content hash.
func Write(root, tenant, actionSlug, preferenceID string, now time.Time,
	env domain.SnapshotEnvelope) (absPath, relPath, hash6 string, err error) {
	content, err := MarshalEnvelope(env)
	if err != nil {
		return "", "", "", fmt.Errorf("marshal snapshot: %w", err)
	}
	content = append(content, '\n')
	name := FileName(now, actionSlug, preferenceID, content)

	tenantDir := filepath.Join(root, "snapshots", tenant)
	if err := os.MkdirAll(tenantDir, 0o755); err != nil {
		return "", "", "", fmt.Errorf("create snapshot dir: %w", err)
	}
	absPath = filepath.Join(tenantDir, name)
	tmp, err := os.CreateTemp(tenantDir, ".snap-*.tmp")
	if err != nil {
		return "", "", "", fmt.Errorf("create temp snapshot: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return "", "", "", fmt.Errorf("write snapshot: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", "", "", fmt.Errorf("close snapshot: %w", err)
	}
	if err := os.Rename(tmpName, absPath); err != nil {
		return "", "", "", fmt.Errorf("rename snapshot: %w", err)
	}
	sum := sha256.Sum256(content)
	hash6 = hex.EncodeToString(sum[:])[:6]
	relPath = filepath.ToSlash(filepath.Join("snapshots", tenant, name))
	return absPath, relPath, hash6, nil
}

// ListJSON returns all snapshot JSON files under root/snapshots sorted by
// path (deleted events sort before disabled events for the same timestamp).
func ListJSON(root string) ([]string, error) {
	base := filepath.Join(root, "snapshots")
	var files []string
	err := filepath.WalkDir(base, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			if os.IsNotExist(walkErr) {
				return nil
			}
			return walkErr
		}
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".json") {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}

// PrivacyLeak describes a forbidden token found in a snapshot file.
type PrivacyLeak struct {
	File  string `json:"file"`
	Token string `json:"token"`
}

// ScanPrivacy scans every snapshot JSON file for forbidden plaintext tokens
// (other-tenant identifiers and sensitive memory text/markers).
func ScanPrivacy(root string, forbidden []string) (files []string, leaks []PrivacyLeak, err error) {
	files, err = ListJSON(root)
	if err != nil {
		return nil, nil, err
	}
	for _, file := range files {
		raw, readErr := os.ReadFile(file)
		if readErr != nil {
			return files, nil, readErr
		}
		text := string(raw)
		for _, token := range forbidden {
			if token == "" {
				continue
			}
			if strings.Contains(text, token) {
				leaks = append(leaks, PrivacyLeak{File: file, Token: token})
			}
		}
	}
	return files, leaks, nil
}

// ReadFile reads a snapshot JSON file by absolute or snapshot-relative path.
func ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
