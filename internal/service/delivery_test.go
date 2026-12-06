package service

import (
	"os"
	"path/filepath"
	"testing"

	"deckflow/internal/domain"
)

// advanceToReview 把已含页面与主张的演示稿推进到 review 阶段并确认页面。
func advanceToReview(t *testing.T, svc *Service, slideID string) {
	t.Helper()
	admin := &Caller{Name: "admin1", Role: domain.RoleAdmin}
	reviewer := &Caller{Name: "rv1", Role: domain.RoleReviewer}
	if _, err := svc.AdvanceStage(admin); err != nil {
		t.Fatalf("to review: %v", err)
	}
	if _, err := svc.ConfirmSlide(reviewer, slideID); err != nil {
		t.Fatalf("confirm: %v", err)
	}
}

// TestDeliveryRoleAndStagePermissions 验证三类投递的角色与阶段约束。
func TestDeliveryRoleAndStagePermissions(t *testing.T) {
	svc := newTestService(t)
	editor := editor("ed1")
	reviewer := &Caller{Name: "rv1", Role: domain.RoleReviewer}
	admin := &Caller{Name: "admin1", Role: domain.RoleAdmin}
	_, _, _, _, slideID, _ := seedToDraft(t, svc)

	// draft 阶段还不能投递引用关系。
	if _, err := svc.DeliverCitations(reviewer); err == nil {
		t.Fatal("citation delivery should be closed before review stage")
	}
	advanceToReview(t, svc, slideID)

	// editor 权限不足，reviewer 才可以。
	if _, err := svc.DeliverCitations(editor); err == nil {
		t.Fatal("editor should not deliver citations")
	}
	rec, err := svc.DeliverCitations(reviewer)
	if err != nil {
		t.Fatalf("deliver citations: %v", err)
	}
	if rec.RecordCount != 1 {
		t.Fatalf("citation count = %d, want 1", rec.RecordCount)
	}
	if _, err := os.Stat(filepath.Join(svc.store.DeliveryDir(), rec.Path)); err != nil {
		t.Fatalf("citation file missing: %v", err)
	}

	// 发布快照需要 publish 阶段与 admin 角色。
	if _, err := svc.DeliverSnapshot(reviewer); err == nil {
		t.Fatal("reviewer should not publish snapshot")
	}
	if _, err := svc.AdvanceStage(admin); err != nil {
		t.Fatalf("to publish: %v", err)
	}
	if _, err := svc.DeliverSnapshot(admin); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
}

// TestSnapshotBlockedByUnsupportedClaim 验证失效主张会阻断发布。
func TestSnapshotBlockedByUnsupportedClaim(t *testing.T) {
	svc := newTestService(t)
	admin := &Caller{Name: "admin1", Role: domain.RoleAdmin}
	_, _, _, evidenceID, slideID, _ := seedToDraft(t, svc)
	advanceToReview(t, svc, slideID)

	// 在 review 阶段删除证据，页面被打回重开，无法进入发布。
	if _, err := svc.DeleteEvidence(editor("ed1"), evidenceID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := svc.AdvanceStage(admin); err == nil {
		t.Fatal("advance to publish should be blocked by reopened slide")
	}

	// 即使手工把阶段推到 publish，快照也必须拒绝含失效主张的页面。
	svc.store.Lock()
	svc.ensureMainDeck().Stage = domain.StagePublish
	svc.store.S().Slides[slideID].Status = domain.SlideConfirmed
	svc.store.Unlock()
	if _, err := svc.DeliverSnapshot(admin); err == nil {
		t.Fatal("snapshot must be rejected when a claim is unsupported")
	}
}

// TestMockCandidatesTracked 验证本地 mock 候选保留来源、状态与调用方。
func TestMockCandidatesTracked(t *testing.T) {
	svc := newTestService(t)
	ed := editor("ed1")
	_, _, _, _, slideID, _ := seedToDraft(t, svc)

	cands, err := svc.GenerateCandidates(ed, slideID, "title")
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(cands) == 0 {
		t.Fatal("expected mock candidates")
	}
	first := cands[0]
	if first.Source != "local-mock" || first.Caller != "ed1" || first.Status != domain.CandidateProposed {
		t.Fatalf("candidate metadata wrong: %+v", first)
	}

	handled, err := svc.HandleCandidate(ed, first.ID, HandleCandidateRequest{Accept: true})
	if err != nil {
		t.Fatalf("accept: %v", err)
	}
	if handled.Status != domain.CandidateAccepted || handled.HandledAt.IsZero() {
		t.Fatalf("candidate should be accepted with handled time: %+v", handled)
	}
	if svc.store.S().Slides[slideID].Title != first.Text {
		t.Fatal("accepted candidate should rewrite slide title")
	}
	if len(svc.store.S().Rewrites) != 1 {
		t.Fatal("accepting a candidate should record a rewrite")
	}

	// 重复处理同一候选应被拒绝。
	if _, err := svc.HandleCandidate(ed, first.ID, HandleCandidateRequest{Accept: false}); err == nil {
		t.Fatal("handled candidate should not be processed twice")
	}
}

// TestRepairStaysOpenAtLaterStage 验证发布前阶段仍可做删除证据等修复操作。
func TestRepairStaysOpenAtLaterStage(t *testing.T) {
	svc := newTestService(t)
	admin := &Caller{Name: "admin1", Role: domain.RoleAdmin}
	_, _, _, evidenceID, slideID, claimID := seedToDraft(t, svc)
	advanceToReview(t, svc, slideID)
	if _, err := svc.AdvanceStage(admin); err != nil {
		t.Fatalf("to publish: %v", err)
	}

	// publish 阶段仍允许删除证据（修复通道保持开放）。
	if _, err := svc.DeleteEvidence(editor("ed1"), evidenceID); err != nil {
		t.Fatalf("delete evidence at publish stage: %v", err)
	}
	if svc.store.S().Claims[claimID].Status != domain.ClaimUnsupported {
		t.Fatal("claim should become unsupported even at publish stage")
	}
	// 快照必须继续被失效主张阻断。
	if _, err := svc.DeliverSnapshot(admin); err == nil {
		t.Fatal("snapshot must stay blocked while claim unsupported")
	}
}
