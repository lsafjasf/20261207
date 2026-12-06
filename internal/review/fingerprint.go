package review

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

func NormalizePath(path string) string {
	path = strings.TrimSpace(path)
	path = filepath.ToSlash(path)
	path = filepath.Clean(path)
	path = strings.TrimPrefix(path, "./")
	return path
}

func NormalizeToken(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(value)), " "))
}

// DedupeKey is the required identity for repeated review opinions:
// code line, issue type and suggested version, scoped by repository/file.
func DedupeKey(repo, path string, line int, issueType, suggestedVersion string) string {
	raw := strings.Join([]string{
		strings.TrimSpace(repo),
		NormalizePath(path),
		fmt.Sprintf("%d", line),
		NormalizeToken(issueType),
		NormalizeToken(suggestedVersion),
	}, "\x00")
	sum := sha256.Sum256([]byte(raw))
	return "dk_" + hex.EncodeToString(sum[:])[:16]
}

func HashPrefix(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])[:12]
}

func DeterministicID(prefix string, parts ...string) string {
	return prefix + "_" + HashPrefix(parts...)
}

func RandomID(prefix string) string {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(raw[:])
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func cloneTime(value time.Time) time.Time {
	if value.IsZero() {
		return time.Time{}
	}
	return value.UTC()
}

func containsString(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func sameLineContext(expected, actual string) bool {
	normalize := func(value string) string {
		return strings.Join(strings.Fields(strings.TrimSpace(value)), " ")
	}
	expected = normalize(expected)
	actual = normalize(actual)
	if expected == "" {
		return true
	}
	return expected == actual || strings.Contains(actual, expected) || strings.Contains(expected, actual)
}
