package commit

import "testing"

func approveProposal(t *testing.T, svc *Service, candIDs []string) *Proposal {
	t.Helper()
	p, err := svc.CreateProposal(CreateProposalInput{CandidateIDs: candIDs, Author: "ada"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SubmitReview(p.ID, ReviewInput{Reviewer: "r1", Status: ReviewApproved}); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestMergeKeepsSourcesAndDoesNotPromoteUnknown(t *testing.T) {
	svc := newTestService(t)
	cands := seedCandidates(t, svc)
	p1 := approveProposal(t, svc, []string{cands[0].ID})
	p2 := approveProposal(t, svc, []string{cands[1].ID})

	merged, err := svc.Merge([]string{p1.ID, p2.ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(merged.Sources) != 2 {
		t.Fatalf("both source proposals must be retained, got %d", len(merged.Sources))
	}
	for _, src := range merged.Sources {
		if len(src.ChangeUnitIDs) == 0 || len(src.CandidateIDs) == 0 {
			t.Fatalf("source %s must keep change-unit and candidate provenance", src.ProposalID)
		}
	}

	statusByName := map[string]TestStatus{}
	for _, claim := range merged.TestClaims {
		statusByName[claim.TestName] = claim.Status
	}
	if statusByName["TestCache"] != TestUnknown {
		t.Fatalf("never-run test must remain unknown after merge, got %s", statusByName["TestCache"])
	}
	if statusByName["TestSession"] != TestFailed {
		t.Fatalf("failed evidence must stay failed, got %s", statusByName["TestSession"])
	}
	if statusByName["TestLogin"] != TestPassed {
		t.Fatalf("real pass should stay passed, got %s", statusByName["TestLogin"])
	}

	got1, _ := svc.GetProposal(p1.ID)
	got2, _ := svc.GetProposal(p2.ID)
	if got1.Status != ProposalMerged || got1.MergedCommit != merged.ID {
		t.Fatal("merged proposals must reference the resulting commit")
	}
	if got2.Status != ProposalMerged {
		t.Fatal("second proposal should also be marked merged")
	}
}

func TestMergeRejectsUnapprovedProposal(t *testing.T) {
	svc := newTestService(t)
	cands := seedCandidates(t, svc)
	draft, _ := svc.CreateProposal(CreateProposalInput{CandidateIDs: []string{cands[0].ID}})

	if _, err := svc.Merge([]string{draft.ID}); err == nil {
		t.Fatal("merge must reject proposals that are not submitted/approved")
	}
	if _, err := svc.Merge(nil); err == nil {
		t.Fatal("merge without sources must fail")
	}
}

func TestVerifyMergedReportsInSyncThenDrift(t *testing.T) {
	svc := newTestService(t)
	cands := seedCandidates(t, svc)
	p1 := approveProposal(t, svc, []string{cands[0].ID})
	merged, _ := svc.Merge([]string{p1.ID})

	report, err := svc.VerifyMerged(merged.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !report.InSync || report.CheckedSources != 1 {
		t.Fatalf("fresh merge should verify in sync: %+v", report)
	}

	// Simulate live evidence changing: a previously passed test now fails.
	simulateEvidenceDrift(svc, "TestLogin", TestFailed)
	drift, err := svc.VerifyMerged(merged.ID)
	if err != nil {
		t.Fatal(err)
	}
	if drift.InSync {
		t.Fatal("verify must detect drift between stored commit and current evidence")
	}
	if len(drift.Problems) == 0 {
		t.Fatal("drift report must explain the mismatch")
	}
}

// simulateEvidenceDrift mutates the live change-unit evidence for a named
// test without touching the merged commit, modeling a re-run after merge.
func simulateEvidenceDrift(svc *Service, testName string, to TestStatus) {
	svc.mu.Lock()
	defer svc.mu.Unlock()
	for _, u := range svc.st.ChangeUnits {
		if u.TestName == testName {
			u.TestStatus = to
		}
	}
	_ = svc.persistLocked()
}

func TestStateSurvivesReload(t *testing.T) {
	svc := newTestService(t)
	cands := seedCandidates(t, svc)
	p := approveProposal(t, svc, []string{cands[0].ID})
	merged, err := svc.Merge([]string{p.ID})
	if err != nil {
		t.Fatal(err)
	}

	reloaded, err := NewService(svc.store, svc.summ)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reloaded.GetMerged(merged.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sources) != 1 || got.Sources[0].ProposalID != p.ID {
		t.Fatal("provenance must survive a reload from JSON")
	}
	report, err := reloaded.VerifyMerged(merged.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !report.InSync {
		t.Fatalf("reloaded state should still verify: %+v", report)
	}
}
