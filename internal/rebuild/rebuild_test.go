package rebuild

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func healthySession(id string) *SessionData {
	return &SessionData{
		Messages: []Message{
			{ID: id + "-m1", SessionID: id, BranchID: id + "-b1"},
			{ID: id + "-m2", SessionID: id, BranchID: id + "-b1", ParentID: id + "-m1"},
		},
		Branches: []Branch{
			{ID: id + "-b1", SessionID: id, MessageIDs: []string{id + "-m1", id + "-m2"}},
		},
		Attachments: []Attachment{{ID: id + "-a1", RefCount: 1}},
		Summary:     Summary{SessionID: id, Version: 2},
	}
}

func TestManifestShowsMissingItemsAndAffectedSessions(t *testing.T) {
	s := newTestStore(t)
	broken := healthySession("s1")
	broken.Branches[0].MessageIDs = append(broken.Branches[0].MessageIDs, "ghost")
	broken.Summary.SessionID = "other"
	if err := s.SaveSession("s1", broken); err != nil {
		t.Fatal(err)
	}
	m, err := BuildManifest(s, NewMockSource().Replay()...)
	if err != nil {
		t.Fatal(err)
	}
	if !m.HasFindings() {
		t.Fatal("expected findings")
	}
	var kinds, sources, affected = map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, f := range m.Findings {
		kinds[f.Kind] = true
		sources[f.Source.Kind] = true
	}
	for _, a := range m.AffectedSessions {
		affected[a.SessionID] = true
	}
	for _, k := range []string{"missing_message", "summary_version_mismatch", "dangling_attachment"} {
		if !kinds[k] {
			t.Errorf("expected finding kind %s, got %v", k, kinds)
		}
	}
	if !sources["store"] || !sources["mock"] {
		t.Errorf("expected findings from store and mock sources, got %v", sources)
	}
	if !affected["s1"] || !affected["mock-incomplete"] {
		t.Errorf("expected s1 and mock-incomplete affected, got %v", affected)
	}
}

func TestMockReplaysIncompleteBranches(t *testing.T) {
	mock := NewMockSource()
	inc := mock.IncompleteBranches()
	if len(inc) == 0 {
		t.Fatal("expected incomplete branches in mock replay")
	}
}

func TestRebuildWritesBatchRecordsAndRollbackPoints(t *testing.T) {
	s := newTestStore(t)
	for _, id := range []string{"a", "b", "c"} {
		if err := s.SaveSession(id, healthySession(id)); err != nil {
			t.Fatal(err)
		}
	}
	m, err := BuildManifest(s)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Rebuild(s, m, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !res.OK || res.Batches != 2 {
		t.Fatalf("expected 2 ok batches, got %+v", res)
	}
	for _, f := range res.BatchFiles {
		var rec BatchRecord
		if err := readJSON(f, &rec); err != nil {
			t.Fatalf("batch record %s: %v", f, err)
		}
		if !rec.Verified {
			t.Errorf("batch %d not verified", rec.Batch)
		}
		if _, err := os.Stat(rec.RollbackPoint.SnapshotFile); err != nil {
			t.Errorf("rollback point missing: %v", err)
		}
	}
	idx, err := LoadIndex(s)
	if err != nil || idx.Version != 1 || len(idx.Sessions) != 3 {
		t.Fatalf("bad index: %+v err=%v", idx, err)
	}
}

func TestRebuildFailureKeepsOldIndex(t *testing.T) {
	s := newTestStore(t)
	if err := s.SaveSession("ok1", healthySession("ok1")); err != nil {
		t.Fatal(err)
	}
	m, err := BuildManifest(s)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Rebuild(s, m, 10)
	if err != nil || !res.OK {
		t.Fatalf("first rebuild: %+v %v", res, err)
	}
	// Corrupt a session file so the next rebuild fails mid-batch.
	if err := s.SaveSession("ok2", healthySession("ok2")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.dir, "data", "ok2.json"), []byte("{bad"), 0o644); err != nil {
		t.Fatal(err)
	}
	m2, err := BuildManifest(s)
	if err == nil {
		res2, _ := Rebuild(s, m2, 10)
		if res2.OK {
			t.Fatal("expected rebuild failure")
		}
	}
	idx, err := LoadIndex(s)
	if err != nil {
		t.Fatal(err)
	}
	if idx.Version != 1 || len(idx.Sessions) != 1 {
		t.Fatalf("old index must stay active, got %+v", idx)
	}
}

func TestDeletedContentNotRestoredFromBackup(t *testing.T) {
	s := newTestStore(t)
	d := healthySession("s1")
	if err := s.SaveSession("s1", d); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteMessage("s1", "s1-m2"); err != nil {
		t.Fatal(err)
	}
	if err := s.BackupSession("s1"); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreSession("s1"); err != nil {
		t.Fatal(err)
	}
	restored, err := s.LoadSession("s1")
	if err != nil {
		t.Fatal(err)
	}
	for _, msg := range restored.Messages {
		if msg.ID == "s1-m2" {
			t.Fatal("deleted message resurrected by backup restore")
		}
	}
}

func TestMigrationFailureForbidsNewStructureWrites(t *testing.T) {
	s := newTestStore(t)
	g := NewWriteGate()
	src := Source{Kind: "store", Name: s.dir}

	if err := g.Migrate("guest", src, func() error { return nil }); err == nil {
		t.Fatal("expected permission denial for role guest")
	}
	if err := g.Migrate("admin", Source{Kind: "unknown"}, func() error { return nil }); err == nil {
		t.Fatal("expected untrusted source rejection")
	}
	if err := g.Migrate("admin", src, func() error { return errors.New("boom") }); err == nil {
		t.Fatal("expected migration failure")
	}
	if err := g.AllowWrite(); !errors.Is(err, ErrWriteGateClosed) {
		t.Fatalf("writes must be forbidden after failed migration, got %v", err)
	}
	if err := g.Migrate("admin", src, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if err := g.AllowWrite(); err != nil {
		t.Fatalf("writes must be allowed after successful migration, got %v", err)
	}
	g.Close("rebuild rolled back")
	if err := g.AllowWrite(); !errors.Is(err, ErrWriteGateClosed) {
		t.Fatalf("writes must be forbidden after gate close, got %v", err)
	}
	if len(g.Audit()) == 0 {
		t.Fatal("expected gate audit events")
	}
}
