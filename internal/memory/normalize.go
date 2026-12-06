package memory

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"unicode"
)

// NormalizeText collapses whitespace and trims a statement for display and
// comparison. Punctuation is kept because it is part of the authored text.
func NormalizeText(text string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
}

// fingerprintText removes case, whitespace and punctuation so that repeated
// narration with different punctuation or spacing maps to one fingerprint.
func fingerprintText(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range strings.ToLower(text) {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Fingerprint returns the stable identity of a (kind, statement) pair.
// The kind is mixed in so the same wording in different categories never
// collapses together.
func Fingerprint(kind Kind, text string) string {
	sum := sha256.Sum256([]byte(string(kind) + "|" + fingerprintText(text)))
	return hex.EncodeToString(sum[:])[:16]
}

// sortRefs orders memory projections by ID so snapshot digests are stable.
func sortRefs(refs []MemoryRef) {
	sort.Slice(refs, func(i, j int) bool { return refs[i].ID < refs[j].ID })
}

// randomToken returns an unpredictable confirmation token.
func randomToken() string {
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		// rand.Read on /dev/urandom failing is not recoverable; fall back to
		// a time-based token rather than panicking in a library call.
		return fmt.Sprintf("tok-%d", sha256.Sum256([]byte(fmt.Sprintf("%p", b))))[:12]
	}
	return hex.EncodeToString(b)
}

// nextID returns prefix-#### using the largest existing numeric suffix.
func nextID(prefix string, existing []string) string {
	max := 0
	marker := prefix + "-"
	for _, id := range existing {
		if !strings.HasPrefix(id, marker) {
			continue
		}
		var n int
		if _, err := fmt.Sscanf(strings.TrimPrefix(id, marker), "%d", &n); err == nil && n > max {
			max = n
		}
	}
	return fmt.Sprintf("%s-%04d", prefix, max+1)
}

// containsString reports whether s is in values.
func containsString(values []string, s string) bool {
	for _, v := range values {
		if v == s {
			return true
		}
	}
	return false
}
