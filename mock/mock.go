// Package mock provides local fixture versions of a document exercising page
// insertion, reordering, deletion and explicit old-anchor reuse. No network
// or third-party dependencies are used.
package mock

import (
	"time"

	"pdfremap"
)

const DocID = "doc-contract-001"

func text(anchor, body string) pdfremap.Paragraph {
	return pdfremap.Paragraph{Anchor: anchor, Kind: "text", Text: body}
}

func footnote(anchor, body string) pdfremap.Paragraph {
	return pdfremap.Paragraph{Anchor: anchor, Kind: "footnote", Text: body}
}

func baseTime() time.Time {
	return time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
}

// Base returns the original three-page version.
func Base() *pdfremap.DocumentVersion {
	version := &pdfremap.DocumentVersion{
		DocID:     DocID,
		VersionID: "v1-base",
		CreatedAt: baseTime(),
		Pages: []pdfremap.Page{
			{
				PageID:  "p001",
				Ordinal: 1,
				Paragraphs: []pdfremap.Paragraph{
					text("a0001", "contract parties and scope"),
					text("a0002", "definitions section"),
				},
			},
			{
				PageID:  "p002",
				Ordinal: 2,
				Paragraphs: []pdfremap.Paragraph{
					text("a0003", "delivery milestones"),
					footnote("a0004", "milestone calendar source"),
					text("a0005", "acceptance criteria"),
				},
			},
			{
				PageID:  "p003",
				Ordinal: 3,
				Paragraphs: []pdfremap.Paragraph{
					text("a0006", "payment terms"),
					footnote("a0007", "bank fee note"),
					text("a0008", "governing law clause"),
				},
			},
		},
		References: []pdfremap.Reference{
			{RefID: "ref-page-1", Kind: "page", Caller: "summary-table", OldLabel: "p2", Anchor: "a0003", OldPageOrd: 2},
			{RefID: "ref-fn-1", Kind: "footnote", Caller: "legal-review", OldLabel: "p2.fn1", Anchor: "a0004", OldPageOrd: 2},
			{RefID: "ref-cite-1", Kind: "citation", Caller: "audit-log", OldLabel: "[1]", Anchor: "a0007", OldPageOrd: 3},
			{RefID: "ref-page-2", Kind: "page", Caller: "summary-table", OldLabel: "p3", Anchor: "a0008", OldPageOrd: 3},
		},
		Conclusions: []pdfremap.Conclusion{
			{ID: "con-1", PageID: "p002", Statement: "delivery schedule is feasible"},
			{ID: "con-2", PageID: "p003", Statement: "payment terms comply with policy"},
		},
	}
	pdfremap.EnsureFingerprints(version)
	return version
}
