package commit

import "testing"

func TestSegmentEditKeepsPreviousVersions(t *testing.T) {
	svc := newTestService(t)
	cands := seedCandidates(t, svc)

	p, err := svc.CreateProposal(CreateProposalInput{CandidateIDs: []string{cands[0].ID}, Author: "ada"})
	if err != nil {
		t.Fatal(err)
	}
	key := p.SegmentOrder[0]
	original := p.Segments[key].Current

	updated, err := svc.EditSegment(p.ID, key, EditSegmentInput{Title: "human title", Body: "human body", Editor: "grace"})
	if err != nil {
		t.Fatal(err)
	}
	cur := updated.Segments[key].Current
	if !cur.Manual || cur.Version != 2 {
		t.Fatalf("human edit must be a new manual version, got %+v", cur)
	}

	history, err := svc.SegmentHistory(p.ID, key)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 {
		t.Fatalf("old value must be retained, got %d versions", len(history))
	}
	if history[0].Title != original.Title || history[0].Manual {
		t.Fatal("version 1 must remain the generated baseline")
	}
	if history[1].Title != "human title" {
		t.Fatal("version 2 must hold the human edit")
	}
}

func TestPiecewiseEditLeavesOtherSegmentsUntouched(t *testing.T) {
	svc := newTestService(t)
	cands := seedCandidates(t, svc)
	p, err := svc.CreateProposal(CreateProposalInput{
		CandidateIDs: []string{cands[0].ID, cands[1].ID}, Author: "ada",
	})
	if err != nil {
		t.Fatal(err)
	}
	first, second := p.SegmentOrder[0], p.SegmentOrder[1]
	before := p.Segments[second].Current.Version

	if _, err := svc.EditSegment(p.ID, first, EditSegmentInput{Body: "only first changes", Editor: "grace"}); err != nil {
		t.Fatal(err)
	}
	after, _ := svc.GetProposal(p.ID)
	if after.Segments[second].Current.Version != before {
		t.Fatal("editing one segment must not touch the others")
	}
	if after.Segments[first].Current.Version != 2 {
		t.Fatal("edited segment should advance one version")
	}
}

func TestReviewTrailPreservesOldValue(t *testing.T) {
	svc := newTestService(t)
	cands := seedCandidates(t, svc)
	p, _ := svc.CreateProposal(CreateProposalInput{CandidateIDs: []string{cands[0].ID}, Author: "ada"})

	if _, err := svc.SubmitReview(p.ID, ReviewInput{Reviewer: "r1", Status: ReviewRejected, Comment: "needs work"}); err != nil {
		t.Fatal(err)
	}
	approved, err := svc.SubmitReview(p.ID, ReviewInput{Reviewer: "r2", Status: ReviewApproved, Comment: "ok"})
	if err != nil {
		t.Fatal(err)
	}
	if approved.Status != ProposalSubmitted || approved.Review != ReviewApproved {
		t.Fatalf("approval should submit proposal, got %s/%s", approved.Status, approved.Review)
	}
	trail, _ := svc.ReviewTrail(p.ID)
	if len(trail) != 2 {
		t.Fatalf("both review records must be kept, got %d", len(trail))
	}
	if trail[0].From != ReviewPending || trail[0].To != ReviewRejected {
		t.Fatalf("first record must preserve pending->rejected, got %+v", trail[0])
	}
	if trail[1].From != ReviewRejected || trail[1].To != ReviewApproved {
		t.Fatalf("second record must preserve rejected->approved, got %+v", trail[1])
	}
}

func TestArchiveWritesJSONAndKeepsOldValues(t *testing.T) {
	svc := newTestService(t)
	cands := seedCandidates(t, svc)
	p, _ := svc.CreateProposal(CreateProposalInput{CandidateIDs: []string{cands[0].ID}, Author: "ada"})
	_, _ = svc.EditSegment(p.ID, p.SegmentOrder[0], EditSegmentInput{Body: "manual", Editor: "grace"})
	_, _ = svc.SubmitReview(p.ID, ReviewInput{Reviewer: "r1", Status: ReviewApproved})

	archive, err := svc.Archive(p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.Proposals) != 1 {
		t.Fatalf("archive should contain the proposal, got %d", len(archive.Proposals))
	}
	archived := archive.Proposals[0]
	if archived.Status != ProposalArchived {
		t.Fatalf("archived proposal marked %s", archived.Status)
	}
	if len(archived.Segments[p.SegmentOrder[0]].Versions) != 2 {
		t.Fatal("archive must keep both generated and manual segment versions")
	}
	if len(archived.ReviewTrail) != 1 {
		t.Fatal("archive must keep the review record")
	}

	reloaded, err := svc.LoadArchive()
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Proposals) != 1 || reloaded.Proposals[0].ID != p.ID {
		t.Fatal("archive JSON must be readable from disk")
	}

	if _, err := svc.EditSegment(p.ID, p.SegmentOrder[0], EditSegmentInput{Body: "x"}); err == nil {
		t.Fatal("archived proposal must reject further edits")
	}
}
