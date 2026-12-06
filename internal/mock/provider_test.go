package mock

import "testing"

func TestOverlapAndPatchOrder(t *testing.T) {
	p := NewProvider()
	mustAdd(t, p, MockCommit{SHA: "x1", Title: "First", Files: []string{"a.go", "b.go"}})
	mustAdd(t, p, MockCommit{SHA: "x2", Title: "Second", Files: []string{"b.go", "c.go"}})

	if got := p.Overlap("x1", "x2"); len(got) != 1 || got[0] != "b.go" {
		t.Fatalf("overlap = %v", got)
	}
	if p.Overlap("x1", "missing") != nil {
		t.Fatal("unknown sha should report no overlap")
	}
	if p.PatchOrder("x1") != 0 || p.PatchOrder("x2") != 1 {
		t.Fatal("patch order not based on submission sequence")
	}
}

func TestTopoOrderRespectsParents(t *testing.T) {
	p := NewProvider()
	mustAdd(t, p, MockCommit{SHA: "child", Title: "C", ParentSHAs: []string{"parent"}})
	mustAdd(t, p, MockCommit{SHA: "parent", Title: "P"})

	order := p.TopoOrder()
	if len(order) != 2 || order[0] != "parent" || order[1] != "child" {
		t.Fatalf("topo order = %v", order)
	}
}

func TestRebaseKeepsPatchIDWithNewSHA(t *testing.T) {
	p := NewProvider()
	original := MockCommit{SHA: "o1", Title: "Same", Files: []string{"f.go"}}
	mustAdd(t, p, original)

	newSHA, rebased, err := p.Rebase("o1", "")
	if err != nil {
		t.Fatalf("rebase: %v", err)
	}
	if newSHA == "o1" || rebased.SHA != newSHA {
		t.Fatal("rebase must issue a new sha")
	}
	if PatchID(*rebased) != PatchID(original) {
		t.Fatal("content patch id must survive a rebase")
	}
}

func TestDuplicateSHARejected(t *testing.T) {
	p := NewProvider()
	mustAdd(t, p, MockCommit{SHA: "dup", Title: "A"})
	if err := p.Add(MockCommit{SHA: "dup", Title: "B"}); err == nil {
		t.Fatal("duplicate sha should be rejected")
	}
}

func mustAdd(t *testing.T, p *Provider, c MockCommit) {
	t.Helper()
	if err := p.Add(c); err != nil {
		t.Fatalf("add %s: %v", c.SHA, err)
	}
}
