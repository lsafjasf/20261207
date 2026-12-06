package release

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

type Catalog struct {
	Tenants []Tenant    `json:"tenants"`
	Diffs   []DiffEntry `json:"diffs"`
}

type Tenant struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Version     string          `json:"version"`
	Features    map[string]bool `json:"features"`
	Permissions []string        `json:"permissions"`
	Revision    int64           `json:"revision"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type DiffEntry struct {
	ID                  string   `json:"id"`
	Version             string   `json:"version"`
	Title               string   `json:"title"`
	Summary             string   `json:"summary"`
	Details             string   `json:"details,omitempty"`
	ChangeType          string   `json:"change_type"`
	TenantIDs           []string `json:"tenant_ids,omitempty"`
	RequiredFeatures    []string `json:"required_features,omitempty"`
	RequiredPermissions []string `json:"required_permissions,omitempty"`
	MaxVersion          string   `json:"max_version,omitempty"`
	Order               int      `json:"order"`
}

type VisibilityScope struct {
	TenantID    string   `json:"tenant_id"`
	Version     string   `json:"version"`
	Features    []string `json:"features"`
	Permissions []string `json:"permissions"`
}

type Preview struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

type ReviewItem struct {
	Position   int       `json:"position"`
	Entry      DiffEntry `json:"entry"`
	Preview    Preview   `json:"preview"`
	PreviewURL string    `json:"preview_url"`
}

type Review struct {
	ID         string          `json:"id"`
	TenantID   string          `json:"tenant_id"`
	Version    string          `json:"version"`
	Status     string          `json:"status"`
	Scope      VisibilityScope `json:"scope"`
	Items      []ReviewItem    `json:"items"`
	CreatedAt  time.Time       `json:"created_at"`
	SnapshotID string          `json:"snapshot_id,omitempty"`
	CacheHit   bool            `json:"cache_hit"`
}

type Snapshot struct {
	ID        string          `json:"id"`
	ReviewID  string          `json:"review_id"`
	TenantID  string          `json:"tenant_id"`
	Version   string          `json:"version"`
	Status    string          `json:"status"`
	Scope     VisibilityScope `json:"scope"`
	Items     []ReviewItem    `json:"items"`
	Digest    string          `json:"digest"`
	SentAt    time.Time       `json:"sent_at"`
	Immutable bool            `json:"immutable"`
}

type RetractionDiff struct {
	Removed  []ReviewItem `json:"removed"`
	Retained []ReviewItem `json:"retained"`
}

type Retraction struct {
	ID         string         `json:"id"`
	TenantID   string         `json:"tenant_id"`
	SnapshotID string         `json:"snapshot_id"`
	EntryIDs   []string       `json:"entry_ids"`
	Reason     string         `json:"reason"`
	CreatedAt  time.Time      `json:"created_at"`
	Diff       RetractionDiff `json:"diff"`
}

type State struct {
	SchemaVersion int                     `json:"schema_version"`
	Tenants       map[string]Tenant       `json:"tenants"`
	Reviews       map[string]Review       `json:"reviews"`
	Snapshots     map[string]Snapshot     `json:"snapshots"`
	Retractions   map[string][]Retraction `json:"retractions"`
}

func EmptyState() State {
	return State{
		SchemaVersion: 1,
		Tenants:       map[string]Tenant{},
		Reviews:       map[string]Review{},
		Snapshots:     map[string]Snapshot{},
		Retractions:   map[string][]Retraction{},
	}
}

func BuildPreview(entry DiffEntry) Preview {
	body := strings.TrimSpace(entry.Summary)
	if details := strings.TrimSpace(entry.Details); details != "" {
		if body != "" {
			body += "\n\n"
		}
		body += details
	}
	return Preview{Title: entry.Title, Body: body}
}

func CanonicalDigest(value any) (string, error) {
	data, err := json.Marshal(value)
	if err != nil {
		return "", fmt.Errorf("marshal digest input: %w", err)
	}
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:]), nil
}

func normalizedSet(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func intersect(left, right []string) []string {
	a := normalizedSet(left)
	b := normalizedSet(right)
	out := make([]string, 0, min(len(a), len(b)))
	for _, value := range a {
		i := sort.SearchStrings(b, value)
		if i < len(b) && b[i] == value {
			out = append(out, value)
		}
	}
	return out
}

func contains(set []string, value string) bool {
	i := sort.SearchStrings(set, value)
	return i < len(set) && set[i] == value
}

var ErrInvalidVersion = errors.New("invalid version")

type semver struct {
	core       []int
	prerelease []string
}

func parseVersion(raw string) (semver, error) {
	raw = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), "v"))
	if raw == "" {
		return semver{}, ErrInvalidVersion
	}
	if i := strings.IndexByte(raw, '+'); i >= 0 {
		raw = raw[:i]
	}
	corePart := raw
	var pre []string
	if i := strings.IndexByte(raw, '-'); i >= 0 {
		corePart = raw[:i]
		pre = strings.Split(raw[i+1:], ".")
		if len(pre) == 0 {
			return semver{}, ErrInvalidVersion
		}
	}
	parts := strings.Split(corePart, ".")
	core := make([]int, len(parts))
	for i, part := range parts {
		if part == "" {
			return semver{}, ErrInvalidVersion
		}
		value := 0
		for _, ch := range part {
			if ch < '0' || ch > '9' {
				return semver{}, ErrInvalidVersion
			}
			value = value*10 + int(ch-'0')
		}
		core[i] = value
	}
	for _, part := range pre {
		if part == "" {
			return semver{}, ErrInvalidVersion
		}
	}
	return semver{core: core, prerelease: pre}, nil
}

func CompareVersions(left, right string) (int, error) {
	a, err := parseVersion(left)
	if err != nil {
		return 0, fmt.Errorf("%q: %w", left, err)
	}
	b, err := parseVersion(right)
	if err != nil {
		return 0, fmt.Errorf("%q: %w", right, err)
	}
	for i := 0; i < max(len(a.core), len(b.core)); i++ {
		av, bv := 0, 0
		if i < len(a.core) {
			av = a.core[i]
		}
		if i < len(b.core) {
			bv = b.core[i]
		}
		if av != bv {
			if av < bv {
				return -1, nil
			}
			return 1, nil
		}
	}
	if len(a.prerelease) == 0 && len(b.prerelease) == 0 {
		return 0, nil
	}
	if len(a.prerelease) == 0 {
		return 1, nil
	}
	if len(b.prerelease) == 0 {
		return -1, nil
	}
	for i := 0; i < min(len(a.prerelease), len(b.prerelease)); i++ {
		if cmp := comparePrerelease(a.prerelease[i], b.prerelease[i]); cmp != 0 {
			return cmp, nil
		}
	}
	switch {
	case len(a.prerelease) < len(b.prerelease):
		return -1, nil
	case len(a.prerelease) > len(b.prerelease):
		return 1, nil
	default:
		return 0, nil
	}
}

func comparePrerelease(left, right string) int {
	leftNum, leftErr := parseNumeric(left)
	rightNum, rightErr := parseNumeric(right)
	switch {
	case leftErr == nil && rightErr == nil:
		if leftNum < rightNum {
			return -1
		}
		if leftNum > rightNum {
			return 1
		}
		return 0
	case leftErr == nil:
		return -1
	case rightErr == nil:
		return 1
	case left < right:
		return -1
	case left > right:
		return 1
	default:
		return 0
	}
}

func parseNumeric(value string) (int, error) {
	if value == "" {
		return 0, ErrInvalidVersion
	}
	n := 0
	for _, ch := range value {
		if ch < '0' || ch > '9' {
			return 0, ErrInvalidVersion
		}
		n = n*10 + int(ch-'0')
	}
	return n, nil
}
