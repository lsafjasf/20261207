package pdfremap_test

import (
	"path/filepath"
	"testing"

	"pdfremap"
	"pdfremap/mock"
)

func TestDeletionUnmapsReferencesAndInvalidatesConclusions(t *testing.T) {
	service := newTestService(t)
	report, err := service.Compare(mock.DocID, "v1-base", "v4-delete")
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}

	unmapped := map[string]bool{"ref-cite-1": false, "ref-page-2": false}
	for _, result := range report.ReferenceResults {
		if _, tracked := unmapped[result.RefID]; tracked {
			unmapped[result.RefID] = true
			if result.Status != pdfremap.StatusUnmapped || result.NewLocation != nil {
				t.Fatalf("%s = %+v, want unmapped with no new location", result.RefID, result)
			}
			if result.NewLabel != result.OldLabel {
				t.Fatalf("%s changed label %q -> %q, old value must be retained", result.RefID, result.OldLabel, result.NewLabel)
			}
			if result.ReviewID == "" {
				t.Fatalf("%s missing review id", result.RefID)
			}
		}
	}
	for refID, seen := range unmapped {
		if !seen {
			t.Fatalf("reference %s not processed", refID)
		}
	}

	if len(report.InvalidatedConclusions) != 1 ||
		report.InvalidatedConclusions[0].ConclusionID != "con-2" ||
		report.InvalidatedConclusions[0].Reason != "page_deleted" {
		t.Fatalf("invalidations = %+v, want only con-2 page_deleted", report.InvalidatedConclusions)
	}

	if entries := service.ListReviews(); len(entries) != 2 {
		t.Fatalf("ListReviews = %d entries, want 2", len(entries))
	}
}

func TestAnchorReuseRequiresConfirmationThenPreservesReference(t *testing.T) {
	reviewPath := filepath.Join(t.TempDir(), "reviews.json")
	service := pdfremap.NewService(reviewPath)
	for _, version := range mock.Versions() {
		if err := service.PutVersion(version); err != nil {
			t.Fatalf("PutVersion: %v", err)
		}
	}

	first, err := service.Compare(mock.DocID, "v1-base", "v5-replace")
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	if len(first.ReviewEntries) != 1 ||
		first.ReviewEntries[0].Kind != pdfremap.ReviewAnchorReuse ||
		first.ReviewEntries[0].Decision != pdfremap.DecisionPending {
		t.Fatalf("anchor reuse review = %+v", first.ReviewEntries)
	}
	citation := resultByRef(first, "ref-cite-1")
	if citation.Status != pdfremap.StatusAnchorReuse || citation.NewLabel != "[1]" {
		t.Fatalf("citation before confirmation = %+v", citation)
	}
	if len(first.InvalidatedConclusions) != 1 ||
		first.InvalidatedConclusions[0].ConclusionID != "con-2" {
		t.Fatalf("page rewrite must invalidate old page conclusion: %+v", first.InvalidatedConclusions)
	}

	reviewID := first.ReviewEntries[0].ReviewID
	entry, err := service.ConfirmReview(reviewID, pdfremap.DecisionApproved, "source verified")
	if err != nil {
		t.Fatalf("ConfirmReview: %v", err)
	}
	if entry.Status != pdfremap.StatusConfirmedKeep {
		t.Fatalf("confirmed entry = %+v", entry)
	}

	second, err := service.Compare(mock.DocID, "v1-base", "v5-replace")
	if err != nil {
		t.Fatalf("second Compare: %v", err)
	}
	citation = resultByRef(second, "ref-cite-1")
	if citation.Status != pdfremap.StatusConfirmedKeep ||
		citation.NewLabel != "[1]" ||
		citation.NewLocation == nil || citation.NewLocation.Anchor != "a0007" {
		t.Fatalf("citation after approval = %+v, want preserved source anchor", citation)
	}

	// A new service instance must recover the human decision from JSON.
	reloaded := pdfremap.NewService(reviewPath)
	for _, version := range mock.Versions() {
		if err := reloaded.PutVersion(version); err != nil {
			t.Fatalf("reloaded PutVersion: %v", err)
		}
	}
	reloadedReport, err := reloaded.Compare(mock.DocID, "v1-base", "v5-replace")
	if err != nil {
		t.Fatalf("reloaded Compare: %v", err)
	}
	if reloadedReport.ReviewEntries[0].Decision != pdfremap.DecisionApproved {
		t.Fatalf("reloaded review = %+v, want approved", reloadedReport.ReviewEntries[0])
	}
	if resultByRef(reloadedReport, "ref-cite-1").Status != pdfremap.StatusConfirmedKeep {
		t.Fatalf("reloaded citation not confirmed: %+v", resultByRef(reloadedReport, "ref-cite-1"))
	}
}

func TestConfirmRejectsUnknownReviewAndInvalidDecision(t *testing.T) {
	service := newTestService(t)
	if _, err := service.ConfirmReview("missing", pdfremap.DecisionApproved, ""); err != pdfremap.ErrNotFound {
		t.Fatalf("missing review error = %v, want ErrNotFound", err)
	}
	if _, err := service.ConfirmReview("missing", "maybe", ""); err != pdfremap.ErrInvalidDecision {
		t.Fatalf("bad decision error = %v, want ErrInvalidDecision", err)
	}
}
