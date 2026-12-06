package main

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"
)

// langPatterns maps a language to its symbol declaration patterns.
var langPatterns = map[string]*regexp.Regexp{
	"go":     regexp.MustCompile(`^func\s+(?:\(([^)]*)\)\s+)?(\w+)\s*\(`),
	"python": regexp.MustCompile(`^(?:async\s+)?def\s+(\w+)\s*\(|^class\s+(\w+)`),
	"js":     regexp.MustCompile(`^(?:export\s+)?(?:async\s+)?function\s+(\w+)|^(?:export\s+)?class\s+(\w+)`),
}

var langByExt = map[string]string{
	".go": "go", ".py": "python", ".js": "js", ".mjs": "js",
}

// Index holds all snippet versions and serves ranked, citable results.
type Index struct {
	snippets map[string]*Snippet // snippet ID -> snippet
	bySymbol map[string][]string // symbol ID -> snippet IDs
	byPath   map[string][]string // repo+path -> snippet IDs
	versions map[string]int      // symbol ID -> latest version
	runID    string
}

func NewIndex(runID string) *Index {
	return &Index{
		snippets: map[string]*Snippet{},
		bySymbol: map[string][]string{},
		byPath:   map[string][]string{},
		versions: map[string]int{},
		runID:    runID,
	}
}

func digestOf(content string) string {
	sum := sha1.Sum([]byte(content))
	return hex.EncodeToString(sum[:])[:12]
}

// symbolID is path-independent so renames keep symbol identity.
func symbolID(lang, name string) string { return lang + ":" + name }

// IndexFile extracts symbols from content and brings new snippet versions
// online. If the path was already indexed with different content, the old
// versions go offline and a StaleFile record is returned.
func (ix *Index) IndexFile(repo, path, content string) (*StaleFile, []Snippet) {
	lang := langByExt[extOf(path)]
	if lang == "" {
		return nil, nil
	}
	key := repo + "/" + path
	newDigest := digestOf(content)
	var stale *StaleFile
	if oldIDs, ok := ix.byPath[key]; ok {
		oldDigest := ""
		for _, id := range oldIDs {
			s := ix.snippets[id]
			if s.Status == StatusOffline {
				continue
			}
			oldDigest = s.Digest
			s.Status = StatusOffline
		}
		delete(ix.byPath, key)
		if oldDigest != "" && oldDigest != newDigest {
			stale = &StaleFile{Path: path, Repo: repo, OldDigest: oldDigest,
				NewDigest: newDigest, Reason: "updated", RunID: ix.runID}
		} else if oldDigest == newDigest {
			return nil, nil // unchanged
		}
	}
	snippets := extractSnippets(repo, path, lang, content, newDigest)
	out := make([]Snippet, 0, len(snippets))
	for _, s := range snippets {
		ix.versions[s.SymbolID]++
		s.Version = ix.versions[s.SymbolID]
		s.RunID = ix.runID
		ix.snippets[s.ID] = &s
		ix.bySymbol[s.SymbolID] = append(ix.bySymbol[s.SymbolID], s.ID)
		ix.byPath[key] = append(ix.byPath[key], s.ID)
		out = append(out, s)
	}
	return stale, out
}

// RenameFile moves a path while keeping symbol IDs and snippet identity.
func (ix *Index) RenameFile(repo, oldPath, newPath string) int {
	oldKey := repo + "/" + oldPath
	ids, ok := ix.byPath[oldKey]
	if !ok {
		return 0
	}
	delete(ix.byPath, oldKey)
	newKey := repo + "/" + newPath
	ix.byPath[newKey] = ids
	for _, id := range ids {
		ix.snippets[id].Path = newPath
	}
	return len(ids)
}

// extractSnippets finds symbol declarations and captures their bodies.
func extractSnippets(repo, path, lang, content, digest string) []Snippet {
	pat := langPatterns[lang]
	lines := strings.Split(content, "\n")
	var out []Snippet
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed != line && lang != "python" {
			continue // top-level only for brace languages
		}
		m := pat.FindStringSubmatch(trimmed)
		if m == nil {
			continue
		}
		name := ""
		for _, g := range m[1:] {
			if g != "" && !strings.Contains(g, " ") {
				name = g
			}
		}
		if name == "" {
			continue
		}
		end := blockEnd(lines, i, lang)
		body := strings.Join(lines[i:end], "\n")
		kind := "func"
		if strings.HasPrefix(trimmed, "class") {
			kind = "class"
		}
		out = append(out, Snippet{
			ID:       fmt.Sprintf("%s/%s#%s@%d", repo, path, name, i+1),
			SymbolID: symbolID(lang, name),
			Symbol:   name, Kind: kind, Lang: lang, Repo: repo, Path: path,
			Start: i + 1, End: end, Content: body,
			Digest: digest, Status: StatusOnline,
		})
	}
	return out
}

// blockEnd returns the exclusive end line of a declaration body.
func blockEnd(lines []string, start int, lang string) int {
	if lang == "python" {
		base := indentOf(lines[start])
		end := start + 1
		for end < len(lines) {
			l := lines[end]
			if strings.TrimSpace(l) != "" && indentOf(l) <= base {
				break
			}
			end++
		}
		return end
	}
	depth, seen := 0, false
	for i := start; i < len(lines); i++ {
		for _, r := range lines[i] {
			switch r {
			case '{':
				depth++
				seen = true
			case '}':
				depth--
			}
		}
		if seen && depth <= 0 {
			return i + 1
		}
	}
	return len(lines)
}

func indentOf(s string) int {
	n := 0
	for _, r := range s {
		if r == ' ' {
			n++
		} else if r == '\t' {
			n += 4
		} else {
			break
		}
	}
	return n
}

func extOf(path string) string {
	if i := strings.LastIndex(path, "."); i >= 0 {
		return path[i:]
	}
	return ""
}
