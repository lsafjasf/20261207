package review

import "testing"

func TestMapAnchorAlongRenameRebaseAndForce(t *testing.T) {
	revisions := []Revision{
		{ID: "rev-initial", CommitSHA: "a"},
		{
			ID: "rev-rename", CommitSHA: "c",
			Mappings: []AnchorMapping{{
				FromRevision: "rev-initial", ToRevision: "rev-rename",
				OldPath: "engine.go", NewPath: "processor.go", OldLine: 17, NewLine: 21,
				Reason: "file-rename", Confidence: 1,
			}},
		},
		{
			ID: "rev-rebase", CommitSHA: "d",
			Mappings: []AnchorMapping{{
				FromRevision: "rev-rename", ToRevision: "rev-rebase",
				OldPath: "processor.go", NewPath: "processor.go", OldLine: 21, NewLine: 24,
				Reason: "rebase", Confidence: .97,
			}},
		},
		{
			ID: "rev-force", CommitSHA: "e", ForcePush: true,
			Mappings: []AnchorMapping{{
				FromRevision: "rev-rebase", ToRevision: "rev-force",
				OldPath: "processor.go", NewPath: "processor.go", OldLine: 24, NewLine: 22,
				Reason: "force-push", Confidence: .72, Changed: true,
			}},
		},
	}
	anchor := Anchor{Path: "engine.go", Line: 17, RevisionID: "rev-initial", CommitSHA: "a", Valid: true}
	mapped, mapping, ok := MapAnchorAlong(revisions, "rev-initial", anchor, "rev-force")
	if !ok || mapping == nil {
		t.Fatalf("MapAnchorAlong ok=%v mapping=%+v", ok, mapping)
	}
	if mapped.Path != "processor.go" || mapped.Line != 22 || mapped.RevisionID != "rev-force" || mapped.CommitSHA != "e" {
		t.Fatalf("mapped anchor = %+v", mapped)
	}
	if mapping.Reason != "force-push" {
		t.Fatalf("last mapping = %+v", mapping)
	}
}

func TestCheckStaleAnchorDetectsChangedContextAndRange(t *testing.T) {
	revision := Revision{
		ID: "rev-edit",
		Files: map[string]FileSnapshot{
			"engine.go": {LineCount: 3, Lines: []string{"package review", "func x() {}", "result := newCode()"}},
		},
	}
	if reason, _, stale := CheckStaleAnchor(revision, IncomingComment{Path: "engine.go", Line: 2, ContextLine: "func old() {}"}); !stale || reason != "context-mismatch" {
		t.Fatalf("context stale = reason %q stale %v", reason, stale)
	}
	if reason, _, stale := CheckStaleAnchor(revision, IncomingComment{Path: "engine.go", Line: 9}); !stale || reason != "line-out-of-range" {
		t.Fatalf("range stale = reason %q stale %v", reason, stale)
	}
	if _, _, stale := CheckStaleAnchor(revision, IncomingComment{Path: "engine.go", Line: 3, ContextLine: "result := newCode()"}); stale {
		t.Fatal("matching current context should not be stale")
	}
}
