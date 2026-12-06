// Package mock is the local stand-in for a git host / remote CI. It supplies
// patch ordering and overlapping-change information entirely in memory so the
// service can run without a real repository.
package mock

import (
	"fmt"
	"sort"
	"strings"
)

// MockCommit is the raw commit metadata a git host would return.
type MockCommit struct {
	SHA        string
	Title      string
	ParentSHAs []string
	Files      []string
	Interface  string
	Version    string
}

// Provider is an in-memory git-like data source.
type Provider struct {
	commits map[string]*MockCommit
	order   []string
	rebaseN int
}

// NewProvider creates an empty provider.
func NewProvider() *Provider {
	return &Provider{commits: map[string]*MockCommit{}}
}

// Add registers a commit at the end of the patch sequence.
func (p *Provider) Add(c MockCommit) error {
	if c.SHA == "" {
		return fmt.Errorf("mock commit requires a SHA")
	}
	if _, exists := p.commits[c.SHA]; exists {
		return fmt.Errorf("duplicate SHA %q", c.SHA)
	}
	p.commits[c.SHA] = &c
	p.order = append(p.order, c.SHA)
	return nil
}

// Get returns the raw metadata for a SHA.
func (p *Provider) Get(sha string) (*MockCommit, bool) {
	c, ok := p.commits[sha]
	return c, ok
}

// PatchOrder reports the position in which patches were submitted. Lower
// numbers come first; unknown SHAs sort last.
func (p *Provider) PatchOrder(sha string) int {
	for i, known := range p.order {
		if known == sha {
			return i
		}
	}
	return len(p.order)
}

// Overlap reports the set of files touched by both commits. An empty slice
// means the changes do not overlap.
func (p *Provider) Overlap(shaA, shaB string) []string {
	a, okA := p.commits[shaA]
	b, okB := p.commits[shaB]
	if !okA || !okB {
		return nil
	}
	seen := map[string]bool{}
	for _, f := range a.Files {
		seen[f] = true
	}
	var overlap []string
	for _, f := range b.Files {
		if seen[f] {
			overlap = append(overlap, f)
		}
	}
	sort.Strings(overlap)
	return overlap
}

// TopoOrder returns SHAs in a patch-respecting topological order: parent
// commits always precede their children, and ties break by submission order.
func (p *Provider) TopoOrder() []string {
	indegree := map[string]int{}
	children := map[string][]string{}
	for sha, c := range p.commits {
		indegree[sha] = 0
		for _, parent := range c.ParentSHAs {
			if _, ok := p.commits[parent]; ok {
				children[parent] = append(children[parent], sha)
				indegree[sha]++
			}
		}
	}
	ready := []string{}
	for sha, d := range indegree {
		if d == 0 {
			ready = append(ready, sha)
		}
	}
	sort.Slice(ready, func(i, j int) bool { return p.PatchOrder(ready[i]) < p.PatchOrder(ready[j]) })
	out := make([]string, 0, len(p.commits))
	for len(ready) > 0 {
		sha := ready[0]
		ready = ready[1:]
		out = append(out, sha)
		for _, child := range children[sha] {
			indegree[child]--
			if indegree[child] == 0 {
				ready = append(ready, child)
				sort.Slice(ready, func(i, j int) bool {
					return p.PatchOrder(ready[i]) < p.PatchOrder(ready[j])
				})
			}
		}
	}
	return out
}

// Rebase simulates `git rebase`: the commit keeps the same content (same
// PatchID) but receives a brand new SHA and drops any stale parent link.
func (p *Provider) Rebase(oldSHA, newParentSHA string) (string, *MockCommit, error) {
	old, ok := p.commits[oldSHA]
	if !ok {
		return "", nil, fmt.Errorf("unknown SHA %q", oldSHA)
	}
	p.rebaseN++
	newSHA := fmt.Sprintf("rebase%d-%s", p.rebaseN, strings.TrimPrefix(oldSHA, "sha"))
	parents := []string{}
	if newParentSHA != "" {
		if _, ok := p.commits[newParentSHA]; !ok {
			return "", nil, fmt.Errorf("unknown new parent %q", newParentSHA)
		}
		parents = append(parents, newParentSHA)
	}
	rebased := &MockCommit{
		SHA:        newSHA,
		Title:      old.Title,
		ParentSHAs: parents,
		Files:      append([]string(nil), old.Files...),
		Interface:  old.Interface,
		Version:    old.Version,
	}
	if err := p.Add(*rebased); err != nil {
		return "", nil, err
	}
	return newSHA, rebased, nil
}

// PatchID derives a content-based identifier. The same files + title produce
// the same PatchID, which is how rebased commits are re-recognized.
func PatchID(c MockCommit) string {
	files := append([]string(nil), c.Files...)
	sort.Strings(files)
	h := strings.NewReplacer(" ", "-").Replace(strings.ToLower(c.Title))
	return "pid:" + h + ":" + strings.Join(files, ",")
}
