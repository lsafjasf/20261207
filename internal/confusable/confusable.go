// Package confusable is a purely local, deterministic mock supplier of
// visually similar characters (形近字). No network access or third-party data
// is used: the table is seeded in-process and closed under symmetry.
package confusable

import (
	"slices"
)

// Mock resolves similar-character candidates from an in-memory table.
type Mock struct {
	table map[string][]string
}

// New builds the mock from hard-coded similarity groups. Each group lists
// characters that may be confused for one another in an OCR result; every
// member maps to every other member (symmetric closure), excluding itself.
func New() *Mock {
	groups := [][]string{
		{"己", "已", "巳"},
		{"未", "末"},
		{"日", "曰"},
		{"土", "士"},
		{"人", "入"},
		{"贝", "见"},
		{"厂", "广"},
		{"刀", "力"},
		{"王", "玉"},
		{"万", "方"},
		{"晴", "睛"},
		{"辩", "辨", "辫"},
		{"拔", "拨"},
		{"载", "裁"},
		{"0", "O", "o"},
		{"1", "l", "I"},
		{"5", "S", "s"},
		{"8", "B"},
		{"n", "h"},
		{"m", "rn"},
	}
	table := make(map[string][]string)
	for _, group := range groups {
		for _, c := range group {
			for _, other := range group {
				if other == c {
					continue
				}
				table[c] = append(table[c], other)
			}
		}
	}
	for c, candidates := range table {
		slices.Sort(candidates)
		table[c] = slices.Compact(candidates)
	}
	return &Mock{table: table}
}

// Candidates returns the similar characters for a single rune, sorted and
// deduplicated. An empty slice means the mock has no suggestion.
func (m *Mock) Candidates(char string) []string {
	if char == "" {
		return nil
	}
	candidates, ok := m.table[char]
	if !ok {
		return nil
	}
	return slices.Clone(candidates)
}

// IsSimilar reports whether two single-rune strings are registered as
// confusable with each other.
func (m *Mock) IsSimilar(a, b string) bool {
	for _, candidate := range m.Candidates(a) {
		if candidate == b {
			return true
		}
	}
	return false
}

// Snapshot returns a copy of the similarity table, for diagnostics and tests.
func (m *Mock) Snapshot() map[string][]string {
	out := make(map[string][]string, len(m.table))
	for c, candidates := range m.table {
		out[c] = slices.Clone(candidates)
	}
	return out
}
