package service

import (
	"testing"
	"time"

	"deckflow/internal/domain"
)

// newTestService 在临时目录构造服务，并把时钟固定为可控时间。
func newTestService(t *testing.T) *Service {
	t.Helper()
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}
	base := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	store.now = func() time.Time {
		base = base.Add(time.Second)
		return base
	}
	return New(store)
}

func editor(name string) *Caller {
	return &Caller{Name: name, Role: domain.RoleEditor}
}

// seedToDraft 接入材料、证据、页面与主张，并推进到 draft 阶段。
func seedToDraft(t *testing.T, svc *Service) (docID, versionID, paragraphID, evidenceID, slideID, claimID string) {
	t.Helper()
	admin := &Caller{Name: "admin1", Role: domain.RoleAdmin}

	doc, err := svc.IngestDocument(editor("ed1"), IngestRequest{
		Title: "研究材料",
		Paragraphs: []ParagraphInput{
			{StableKey: "p1", Text: "原文第一段：系统采用版本化绑定。"},
			{StableKey: "p2", Text: "原文第二段：删除证据会让主张失效。"},
		},
	})
	if err != nil {
		t.Fatalf("ingest: %v", err)
	}
	docID = doc.ID
	versionID = doc.VersionIDs[0]
	paragraphID = svc.store.S().Versions[versionID].ParagraphIDs[0]

	if _, err := svc.AdvanceStage(admin); err != nil {
		t.Fatalf("advance to evidence: %v", err)
	}
	ev, err := svc.CreateEvidence(editor("ed1"), CreateEvidenceRequest{
		VersionID:   versionID,
		ParagraphID: paragraphID,
		Quote:       "系统采用版本化绑定。",
	})
	if err != nil {
		t.Fatalf("create evidence: %v", err)
	}
	evidenceID = ev.ID

	if _, err := svc.AdvanceStage(admin); err != nil {
		t.Fatalf("advance to draft: %v", err)
	}
	slide, err := svc.CreateSlide(editor("ed1"), CreateSlideRequest{Title: "页面一"})
	if err != nil {
		t.Fatalf("create slide: %v", err)
	}
	slideID = slide.ID
	claim, err := svc.CreateClaim(editor("ed1"), CreateClaimRequest{
		SlideID:    slideID,
		Text:       "主张：绑定关系可追溯到原文。",
		EvidenceID: evidenceID,
	})
	if err != nil {
		t.Fatalf("create claim: %v", err)
	}
	claimID = claim.ID
	return
}

// TestEvidenceDeleteInvalidatesClaim 验证“删除证据不能让主张继续有效”。
func TestEvidenceDeleteInvalidatesClaim(t *testing.T) {
	svc := newTestService(t)
	_, _, _, evidenceID, slideID, claimID := seedToDraft(t, svc)

	if _, err := svc.DeleteEvidence(editor("ed1"), evidenceID); err != nil {
		t.Fatalf("delete evidence: %v", err)
	}

	claim := svc.store.S().Claims[claimID]
	if claim.Status != domain.ClaimUnsupported {
		t.Fatalf("claim status = %s, want unsupported", claim.Status)
	}

	trace, err := svc.TraceSlide(&Caller{Name: "v1", Role: domain.RoleViewer}, slideID)
	if err != nil {
		t.Fatalf("trace: %v", err)
	}
	if len(trace.Claims) != 1 || trace.Claims[0].Evidence == nil || trace.Claims[0].Evidence.Alive {
		t.Fatalf("trace should retain deleted evidence history: %+v", trace)
	}
}

// TestUpdateReopensOnlyAffectedSlide 验证材料更新只重开命中的页面。
func TestUpdateReopensOnlyAffectedSlide(t *testing.T) {
	svc := newTestService(t)
	admin := &Caller{Name: "admin1", Role: domain.RoleAdmin}
	reviewer := &Caller{Name: "rv1", Role: domain.RoleReviewer}
	docID, _, _, _, slideID, _ := seedToDraft(t, svc)

	// 第二个页面引用 p2，用来验证未命中的页面不被重开。
	versionID := svc.store.S().Documents[docID].VersionIDs[0]
	p2 := svc.store.S().Versions[versionID].ParagraphIDs[1]
	ev2, err := svc.CreateEvidence(editor("ed1"), CreateEvidenceRequest{
		VersionID: versionID, ParagraphID: p2, Quote: "删除证据会让主张失效。",
	})
	if err != nil {
		t.Fatalf("evidence 2: %v", err)
	}
	slide2, err := svc.CreateSlide(editor("ed1"), CreateSlideRequest{Title: "页面二"})
	if err != nil {
		t.Fatalf("slide 2: %v", err)
	}
	if _, err := svc.CreateClaim(editor("ed1"), CreateClaimRequest{
		SlideID: slide2.ID, Text: "第二个主张", EvidenceID: ev2.ID,
	}); err != nil {
		t.Fatalf("claim 2: %v", err)
	}

	if _, err := svc.AdvanceStage(admin); err != nil {
		t.Fatalf("advance to review: %v", err)
	}
	if _, err := svc.ConfirmSlide(reviewer, slideID); err != nil {
		t.Fatalf("confirm slide 1: %v", err)
	}
	if _, err := svc.ConfirmSlide(reviewer, slide2.ID); err != nil {
		t.Fatalf("confirm slide 2: %v", err)
	}

	// 仅更新 p1 的文本：只有页面一应被重开。
	impact, err := svc.UpdateDocument(editor("ed1"), docID, []ParagraphInput{
		{StableKey: "p1", Text: "原文第一段（修订）：版本绑定可追溯。"},
		{StableKey: "p2", Text: "原文第二段：删除证据会让主张失效。"},
	})
	if err != nil {
		t.Fatalf("update document: %v", err)
	}
	if len(impact.ReopenedSlides) != 1 || impact.ReopenedSlides[0] != slideID {
		t.Fatalf("reopened = %v, want only %s", impact.ReopenedSlides, slideID)
	}
	if svc.store.S().Slides[slideID].Status != domain.SlideReopened {
		t.Fatalf("slide 1 should be reopened")
	}
	if svc.store.S().Slides[slide2.ID].Status != domain.SlideConfirmed {
		t.Fatalf("slide 2 should stay confirmed")
	}
	if svc.store.S().Documents[docID].CurrentVersion != 2 {
		t.Fatalf("document version should advance to 2")
	}
}

// TestStageAndRoleGates 验证操作按步骤开放且受角色权限约束。
func TestStageAndRoleGates(t *testing.T) {
	svc := newTestService(t)

	// ingest 阶段不能创建证据。
	if _, err := svc.CreateEvidence(editor("ed1"), CreateEvidenceRequest{}); err == nil {
		t.Fatal("evidence creation should be blocked at ingest stage")
	}
	// viewer 不能接入材料。
	_, err := svc.IngestDocument(&Caller{Name: "v1", Role: domain.RoleViewer}, IngestRequest{
		Title: "x", Paragraphs: []ParagraphInput{{StableKey: "p", Text: "t"}},
	})
	if apiErr, ok := err.(*APIError); !ok || apiErr.Status != 403 {
		t.Fatalf("viewer ingest error = %v, want 403", err)
	}
	// 缺少身份头。
	if _, err := svc.GetWorkflow(nil); err == nil {
		t.Fatal("nil caller should be rejected")
	}
}
