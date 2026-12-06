package service_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"changenotes/internal/domain"
	"changenotes/internal/service"
	"changenotes/internal/store"
)

func recoverAll(t *testing.T, svc *service.Service) {
	t.Helper()
	if _, err := svc.Recover(testRelease, "t"); err != nil {
		t.Fatalf("recover: %v", err)
	}
}

func TestDeliverDeduplicatesAndWritesJSON(t *testing.T) {
	svc, st := newSeededService(t)
	recoverAll(t, svc)
	d, err := svc.Deliver(testRelease, "tester")
	if err != nil {
		t.Fatalf("deliver: %v", err)
	}
	if d.Revision != 1 || d.ItemCount != 8 {
		t.Fatalf("delivery rev=%d items=%d want 1/8", d.Revision, d.ItemCount)
	}
	if d.Dedup.DuplicateEntriesRemoved != 5 {
		t.Fatalf("duplicates removed=%d want 5", d.Dedup.DuplicateEntriesRemoved)
	}
	seenKeys := map[string]int{}
	var merged *domain.NoteItem
	for i := range d.Items {
		it := &d.Items[i]
		seenKeys[it.Key]++
		if it.Key == "fix-notify-retry-loss" {
			merged = it
		}
		for _, ref := range it.Sources {
			if ref.ID == "INC-1001" || ref.ID == "C-1901" {
				t.Fatalf("old v1.9.0 source leaked into delivery: %s", refKey(ref))
			}
		}
	}
	for key, n := range seenKeys {
		if n > 1 {
			t.Fatalf("duplicate delivery key %s x%d", key, n)
		}
	}
	if merged == nil || len(merged.Origins) != 3 {
		t.Fatalf("merged triple-source item missing: %+v", merged)
	}
	if _, err := os.Stat(d.FilePath); err != nil {
		t.Fatalf("delivery file not written: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(st.Dir(), "deliveries", "change-notes-"+testRelease+".json"))
	if err != nil {
		t.Fatalf("read canonical delivery: %v", err)
	}
	var onDisk domain.Delivery
	if err := json.Unmarshal(raw, &onDisk); err != nil {
		t.Fatalf("delivery file invalid JSON: %v", err)
	}
	if onDisk.ItemCount != 8 || onDisk.Revision != 1 {
		t.Fatalf("on-disk delivery mismatch: rev=%d items=%d", onDisk.Revision, onDisk.ItemCount)
	}
	if mirror, err := os.ReadFile(filepath.Join(st.Dir(), "deliveries", "change-notes.json")); err != nil {
		t.Fatalf("stable delivery mirror missing: %v", err)
	} else {
		var mirrored domain.Delivery
		if err := json.Unmarshal(mirror, &mirrored); err != nil || mirrored.Revision != 1 {
			t.Fatalf("stable mirror invalid: err=%v rev=%d", err, mirrored.Revision)
		}
	}
	if got, err := svc.GetDelivery(testRelease, 0); err != nil || got.Revision != 1 {
		t.Fatalf("GetDelivery latest: %+v err=%v", got, err)
	}
	d2, err := svc.Deliver(testRelease, "tester")
	if err != nil {
		t.Fatal(err)
	}
	if d2.Revision != 2 || d2.ItemCount != 8 {
		t.Fatalf("redelivery rev=%d items=%d", d2.Revision, d2.ItemCount)
	}
}

func TestWithdrawUpdatesOnlyTargetParagraph(t *testing.T) {
	svc, _ := newSeededService(t)
	recoverAll(t, svc)
	before, _ := svc.GetRelease(testRelease)
	beforeStates := map[string]string{}
	for _, p := range before.Paragraphs {
		beforeStates[p.ID] = p.State
	}

	res, err := svc.Withdraw(service.WithdrawRequest{
		ReleaseVersion: testRelease, TargetType: "paragraph", TargetID: "P-commit-C-2403",
		Reason: "需要重写", Actor: "reviewer",
	})
	if err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	if len(res.Affected) != 1 || res.Affected[0].State != domain.StateWithdrawn {
		t.Fatalf("unexpected affected: %+v", res.Affected)
	}
	after, _ := svc.GetRelease(testRelease)
	withdrawn := 0
	for _, p := range after.Paragraphs {
		if p.State == domain.StateWithdrawn {
			withdrawn++
		}
		if p.ID != "P-commit-C-2403" && p.State != beforeStates[p.ID] {
			t.Fatalf("paragraph %s state changed %s -> %s by withdrawal", p.ID, beforeStates[p.ID], p.State)
		}
	}
	if withdrawn != 1 {
		t.Fatalf("withdrawn count=%d want 1", withdrawn)
	}

	d, err := svc.Deliver(testRelease, "publisher")
	if err != nil {
		t.Fatal(err)
	}
	if d.ItemCount != 7 {
		t.Fatalf("items after withdrawal=%d want 7", d.ItemCount)
	}
	for _, it := range d.Items {
		if it.Key == "fix-auth-token-singleflight" {
			t.Fatal("withdrawn key still delivered")
		}
	}
	after2, _ := svc.GetRelease(testRelease)
	keyHits := 0
	for _, p := range after2.Paragraphs {
		if p.DedupKey == "fix-auth-token-singleflight" {
			keyHits++
		}
	}
	if keyHits != 1 {
		t.Fatalf("withdrawn fact resurrected as %d paragraphs", keyHits)
	}

	if _, err := svc.Withdraw(service.WithdrawRequest{ReleaseVersion: testRelease, TargetType: "paragraph", TargetID: "P-nope"}); err == nil {
		t.Fatal("expected not found")
	}
	if _, err := svc.Withdraw(service.WithdrawRequest{ReleaseVersion: testRelease, TargetType: "paragraph", TargetID: "P-commit-C-2403"}); err == nil {
		t.Fatal("expected conflict on duplicate withdrawal")
	}
}

func TestWithdrawBySourceAffectsBoundParagraphs(t *testing.T) {
	svc, _ := newSeededService(t)
	recoverAll(t, svc)
	res, err := svc.Withdraw(service.WithdrawRequest{
		ReleaseVersion: testRelease, TargetType: "source", TargetID: "rollback:RB-2041",
		Reason: "回滚来源撤回演练", Actor: "security",
	})
	if err != nil {
		t.Fatalf("withdraw by source: %v", err)
	}
	want := map[string]bool{
		"P-rollback-RB-2041":  false,
		"P-incident-INC-2041": false,
		"P-commit-C-2400":     false,
	}
	if len(res.Affected) != 3 {
		t.Fatalf("affected=%d want 3: %v", len(res.Affected), paragraphIDsFrom(res.Affected))
	}
	for _, p := range res.Affected {
		if _, ok := want[p.ID]; !ok {
			t.Fatalf("unexpected affected paragraph %s", p.ID)
		}
		want[p.ID] = true
		if p.State != domain.StateWithdrawn {
			t.Fatalf("%s not withdrawn", p.ID)
		}
	}
	for id, hit := range want {
		if !hit {
			t.Fatalf("expected %s affected", id)
		}
	}
}

func paragraphIDsFrom(ps []*domain.Paragraph) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.ID
	}
	return out
}

func TestRevokeRollbackRereviewsAndRetains(t *testing.T) {
	svc, st := newSeededService(t)
	recoverAll(t, svc)
	detail, err := svc.RevokeRollback("RB-2041", "修复验证通过，撤销回滚", "security")
	if err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if detail.Rollback.Status != domain.RollbackRevoked {
		t.Fatalf("rollback status=%s", detail.Rollback.Status)
	}
	if len(detail.Rollback.Timeline) != 3 || detail.Rollback.Timeline[2].Action != "revoked" {
		t.Fatalf("timeline not appended: %+v", detail.Rollback.Timeline)
	}
	ids := map[string]bool{}
	for _, p := range detail.AffectedParagraphs {
		ids[p.ID] = true
		if p.State != domain.StateRereview {
			t.Fatalf("%s state=%s want rereview", p.ID, p.State)
		}
		last := p.History[len(p.History)-1]
		if last.Action != "rollback_revoked_rereview" || last.From != domain.StateDraft {
			t.Fatalf("unexpected last history: %+v", last)
		}
	}
	for _, id := range []string{"P-rollback-RB-2041", "P-incident-INC-2041", "P-commit-C-2400"} {
		if !ids[id] {
			t.Fatalf("%s not re-reviewed", id)
		}
	}
	if ids["P-commit-C-2401"] {
		t.Fatal("fix commit C-2401 should not be in rollback revocation scope")
	}
	if detail.FailureRecord == nil || detail.FailureRecord.ID != "INC-2041" || detail.FailureRecord.Status != "resolved" {
		t.Fatalf("failure record not retained: %+v", detail.FailureRecord)
	}
	src := map[string]bool{}
	for _, r := range detail.RetainedSources {
		src[r.Kind+":"+r.ID] = true
	}
	for _, k := range []string{"rollback:RB-2041", "incident:INC-2041", "commit:C-2400"} {
		if !src[k] {
			t.Fatalf("retained source missing %s", k)
		}
	}
	if _, err := svc.GetIncident("INC-2041"); err != nil {
		t.Fatalf("current incident lost: %v", err)
	}
	if _, err := svc.GetIncident("INC-1001"); err != nil {
		t.Fatalf("old incident record must be retained in store: %v", err)
	}
	reopened, err := store.Open(st.Dir())
	if err != nil {
		t.Fatal(err)
	}
	var rb *domain.Rollback
	for _, r := range reopened.State().Rollbacks {
		if r.ID == "RB-2041" {
			rb = r
		}
	}
	if rb == nil || rb.Status != domain.RollbackRevoked {
		t.Fatalf("revocation not persisted: %+v", rb)
	}
	if _, err := svc.RevokeRollback("RB-2041", "again", "security"); err == nil {
		t.Fatal("duplicate revocation should conflict")
	}
	for _, id := range []string{"P-rollback-RB-2041", "P-incident-INC-2041", "P-commit-C-2400"} {
		if _, err := svc.ReviewParagraph(testRelease, id, "approve", "lead", "ok"); err != nil {
			t.Fatal(err)
		}
	}
	d, err := svc.Deliver(testRelease, "publisher")
	if err != nil {
		t.Fatal(err)
	}
	if d.ItemCount != 8 {
		t.Fatalf("after re-review delivery items=%d want 8", d.ItemCount)
	}
}

func TestConflictSummaryComesFromLocalMock(t *testing.T) {
	svc, _ := newSeededService(t)
	recoverAll(t, svc)
	sum, err := svc.ConflictSummary(testRelease)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Source != "local-mock/conflicts/v1" || sum.Total != 4 {
		t.Fatalf("summary source=%s total=%d", sum.Source, sum.Total)
	}
	if sum.ByType["duplicate_fact"] != 1 || sum.ByType["old_incident_leak"] != 1 ||
		sum.ByType["status_mismatch"] != 1 || sum.ByType["order_conflict"] != 1 {
		t.Fatalf("by type wrong: %v", sum.ByType)
	}
	if status := conflictStatusOf(sum, "CF-2401-03"); status != "resolved" {
		t.Fatalf("old leak conflict status=%s want resolved", status)
	}
	if status := conflictStatusOf(sum, "CF-2401-02"); status != "flagged" {
		t.Fatalf("status mismatch conflict=%s want flagged", status)
	}
}

func conflictStatusOf(s *domain.ConflictSummary, id string) string {
	for _, it := range s.Items {
		if it.ID == id {
			return it.Status
		}
	}
	return ""
}
