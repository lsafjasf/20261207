package pdfremap_test

import (
	"path/filepath"
	"testing"

	"pdfremap"
	"pdfremap/mock"
)

func newTestService(t *testing.T) *pdfremap.Service {
	t.Helper()
	service := pdfremap.NewService(filepath.Join(t.TempDir(), "reviews.json"))
	for _, version := range mock.Versions() {
		if err := service.PutVersion(version); err != nil {
			t.Fatalf("PutVersion: %v", err)
		}
	}
	return service
}

func resultByRef(report *pdfremap.MappingReport, refID string) pdfremap.ReferenceResult {
	for _, result := range report.ReferenceResults {
		if result.RefID == refID {
			return result
		}
	}
	return pdfremap.ReferenceResult{}
}

func TestInsertionShiftsReferencesAndAllocatesFreshAnchors(t *testing.T) {
	service := newTestService(t)
	report, err := service.Compare(mock.DocID, "v1-base", "v2-insert")
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}

	cases := map[string]struct {
		status string
		label  string
		page   int
	}{
		"ref-page-1": {pdfremap.StatusMapped, "p3", 3},
		"ref-fn-1":   {pdfremap.StatusMapped, "p3.fn1", 3},
		"ref-cite-1": {pdfremap.StatusMapped, "[1]", 4},
		"ref-page-2": {pdfremap.StatusMapped, "p4", 4},
	}
	for refID, want := range cases {
		got := resultByRef(report, refID)
		if got.Status != want.status || got.NewLabel != want.label ||
			got.NewLocation == nil || got.NewLocation.PageOrdinal != want.page {
			t.Fatalf("%s = %+v, want status=%s label=%s page=%d", refID, got, want.status, want.label, want.page)
		}
	}
	if len(report.ReviewEntries) != 0 {
		t.Fatalf("insertion created unexpected reviews: %+v", report.ReviewEntries)
	}
	if len(report.InvalidatedConclusions) != 0 {
		t.Fatalf("insertion invalidated conclusions: %+v", report.InvalidatedConclusions)
	}

	inserted, err := service.GetVersion(mock.DocID, "v2-insert")
	if err != nil {
		t.Fatalf("GetVersion: %v", err)
	}
	insertedPage := inserted.Pages[1]
	for _, paragraph := range insertedPage.Paragraphs {
		if paragraph.Anchor == "a0004" {
			t.Fatalf("new page occupied old anchor a0004: %+v", insertedPage.Paragraphs)
		}
	}
}

func TestReorderUpdatesPositionsWithoutReviews(t *testing.T) {
	service := newTestService(t)
	report, err := service.Compare(mock.DocID, "v1-base", "v3-reorder")
	if err != nil {
		t.Fatalf("Compare: %v", err)
	}
	if len(report.PageMoves) != 2 {
		t.Fatalf("PageMoves = %+v, want 2 moves", report.PageMoves)
	}
	first := resultByRef(report, "ref-page-1")
	if first.NewLabel != "p3" || first.NewLocation.PageOrdinal != 3 {
		t.Fatalf("moved page ref = %+v, want ordinal 3", first)
	}
	second := resultByRef(report, "ref-page-2")
	if second.NewLabel != "p2" || second.NewLocation.PageOrdinal != 2 {
		t.Fatalf("moved page ref = %+v, want ordinal 2", second)
	}
	if len(report.ReviewEntries) != 0 {
		t.Fatalf("reorder created reviews: %+v", report.ReviewEntries)
	}
}
