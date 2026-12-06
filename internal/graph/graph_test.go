package graph

import (
	"testing"
)

func buildTestGraph(t *testing.T) *Graph {
	t.Helper()
	g := New()
	for _, id := range []string{"pref", "summary", "rec", "cache", "digest"} {
		g.AddNode(Node{ID: id, Kind: "x"})
	}
	edges := [][3]string{
		{"summary", "pref", "derives"},
		{"rec", "summary", "uses"},
		{"rec", "pref", "derives"},
		{"cache", "summary", "caches"},
		{"digest", "cache", "references"},
	}
	for _, e := range edges {
		if err := g.AddEdge(e[0], e[1], e[2]); err != nil {
			t.Fatalf("add edge %v: %v", e, err)
		}
	}
	return g
}

func TestReverseBFSReachesTransitiveDependents(t *testing.T) {
	g := buildTestGraph(t)
	hits := g.ReverseBFS("pref")
	if len(hits) != 5 {
		t.Fatalf("expected 5 hits, got %d: %+v", len(hits), hits)
	}

	byID := map[string]ImpactHit{}
	for _, h := range hits {
		byID[h.Node.ID] = h
	}

	if byID["pref"].Depth != 0 || len(byID["pref"].Path) != 1 {
		t.Fatalf("root hit wrong: %+v", byID["pref"])
	}
	if byID["summary"].Depth != 1 {
		t.Fatalf("summary depth = %d, want 1", byID["summary"].Depth)
	}
	// rec is directly linked to pref as well as via summary; BFS shortest
	// path must pick the direct edge at depth 1.
	if byID["rec"].Depth != 1 || len(byID["rec"].Path) != 2 {
		t.Fatalf("rec hit wrong: %+v", byID["rec"])
	}
	if got := byID["cache"].Path; len(got) != 3 || got[0] != "pref" || got[1] != "summary" || got[2] != "cache" {
		t.Fatalf("cache path wrong: %v", got)
	}
	if got := byID["digest"].Depth; got != 3 {
		t.Fatalf("digest depth = %d, want 3", got)
	}
}

func TestReverseBFSDeterministicOrder(t *testing.T) {
	g := buildTestGraph(t)
	first := g.ReverseBFS("pref")
	second := g.ReverseBFS("pref")
	if len(first) != len(second) {
		t.Fatal("traversal length differs")
	}
	for i := range first {
		if first[i].Node.ID != second[i].Node.ID {
			t.Fatalf("non-deterministic order at %d: %s vs %s", i, first[i].Node.ID, second[i].Node.ID)
		}
	}
}

func TestAddEdgeRejectsMissingNode(t *testing.T) {
	g := New()
	g.AddNode(Node{ID: "a"})
	if err := g.AddEdge("a", "missing", "x"); err == nil {
		t.Fatal("expected error for missing target")
	}
	if err := g.AddEdge("missing", "a", "x"); err == nil {
		t.Fatal("expected error for missing source")
	}
}

func TestDependentsSorted(t *testing.T) {
	g := buildTestGraph(t)
	got := g.Dependents("pref")
	want := []string{"rec", "summary"}
	if len(got) != len(want) {
		t.Fatalf("dependents = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("dependents = %v, want sorted %v", got, want)
		}
	}
}
