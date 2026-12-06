package pdfremap

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// Fingerprint returns a stable content hash. Identical content in any
// version yields the same fingerprint, so pages and paragraphs can be
// matched across versions without trusting ordinal positions.
func Fingerprint(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:16])
}

// ParagraphFingerprint hashes the paragraph kind and text.
func ParagraphFingerprint(kind, text string) string {
	return Fingerprint("paragraph", kind, text)
}

// PageFingerprint hashes the ordered paragraph fingerprints of a page.
func PageFingerprint(paragraphs []Paragraph) string {
	parts := make([]string, 0, len(paragraphs)*2)
	for _, paragraph := range paragraphs {
		parts = append(parts, paragraph.Kind, paragraph.Fingerprint)
	}
	return Fingerprint(append([]string{"page"}, parts...)...)
}

// EnsureFingerprints fills missing fingerprints on a version in place.
func EnsureFingerprints(version *DocumentVersion) {
	for pageIndex := range version.Pages {
		page := &version.Pages[pageIndex]
		for paragraphIndex := range page.Paragraphs {
			paragraph := &page.Paragraphs[paragraphIndex]
			if paragraph.Fingerprint == "" {
				paragraph.Fingerprint = ParagraphFingerprint(paragraph.Kind, paragraph.Text)
			}
		}
		if page.Fingerprint == "" {
			page.Fingerprint = PageFingerprint(page.Paragraphs)
		}
	}
}

// allocator hands out monotonic numeric ids. The seed is derived from all
// ids already present across versions so a fresh id can never collide with
// an anchor or page id that existed in an older version.
type allocator struct {
	next int
}

func newAllocator(used []string) *allocator {
	highest := 0
	for _, identifier := range used {
		digits := strings.TrimLeft(identifier, "par")
		if digits == identifier {
			continue
		}
		if value, err := strconv.Atoi(digits); err == nil && value > highest {
			highest = value
		}
	}
	return &allocator{next: highest + 1}
}

func (allocator *allocator) pageID() string {
	value := allocator.next
	allocator.next++
	return fmt.Sprintf("p%03d", value)
}

func (allocator *allocator) anchor() string {
	value := allocator.next
	allocator.next++
	return fmt.Sprintf("a%04d", value)
}

func (allocator *allocator) reviewID() string {
	value := allocator.next
	allocator.next++
	return fmt.Sprintf("r%04d", value)
}
