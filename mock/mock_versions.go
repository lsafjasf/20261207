package mock

import "pdfremap"

// Insertion places a brand-new page between page 1 and page 2. Existing pages
// shift down; one inserted paragraph explicitly requests an old anchor.
func Insertion() *pdfremap.DocumentVersion {
	base := Base()
	version := &pdfremap.DocumentVersion{
		DocID:     DocID,
		VersionID: "v2-insert",
		CreatedAt: baseTime().AddDate(0, 0, 1),
		Pages: []pdfremap.Page{
			{Ordinal: 1, Paragraphs: base.Pages[0].Paragraphs},
			{
				Ordinal: 2,
				Paragraphs: []pdfremap.Paragraph{
					// New content always gets a fresh anchor; old anchors stay
					// reserved and are never occupied automatically.
					{Kind: "text", Text: "newly added risk register"},
					{Kind: "footnote", Text: "inserted risk footnote"},
				},
			},
			{Ordinal: 3, Paragraphs: shifted(base.Pages[1].Paragraphs)},
			{Ordinal: 4, Paragraphs: shifted(base.Pages[2].Paragraphs)},
		},
		References:  base.References,
		Conclusions: base.Conclusions,
	}
	pdfremap.EnsureFingerprints(version)
	return version
}

// Replacement rewrites the payment page: the old footnote disappears and new
// content explicitly asks to inherit its anchor. Because that anchor no longer
// exists, the request is parked for human confirmation rather than applied.
func Replacement() *pdfremap.DocumentVersion {
	base := Base()
	version := &pdfremap.DocumentVersion{
		DocID:     DocID,
		VersionID: "v5-replace",
		CreatedAt: baseTime().AddDate(0, 0, 4),
		Pages: []pdfremap.Page{
			{Ordinal: 1, Paragraphs: base.Pages[0].Paragraphs},
			{Ordinal: 2, Paragraphs: base.Pages[1].Paragraphs},
			{
				Ordinal: 3,
				Paragraphs: []pdfremap.Paragraph{
					text("a0006", "payment terms"),
					{Anchor: "a0007", Kind: "footnote", Text: "revised bank fee note"},
					text("a0008", "governing law clause"),
				},
			},
		},
		References:  base.References,
		Conclusions: base.Conclusions,
	}
	pdfremap.EnsureFingerprints(version)
	return version
}

// Reorder swaps the last two pages without changing their content.
func Reorder() *pdfremap.DocumentVersion {
	base := Base()
	version := &pdfremap.DocumentVersion{
		DocID:     DocID,
		VersionID: "v3-reorder",
		CreatedAt: baseTime().AddDate(0, 0, 2),
		Pages: []pdfremap.Page{
			{Ordinal: 1, Paragraphs: base.Pages[0].Paragraphs},
			{Ordinal: 2, Paragraphs: base.Pages[2].Paragraphs},
			{Ordinal: 3, Paragraphs: base.Pages[1].Paragraphs},
		},
		References:  base.References,
		Conclusions: base.Conclusions,
	}
	pdfremap.EnsureFingerprints(version)
	return version
}

// Deletion removes the payment page. Its references become unmappable and its
// conclusion must be invalidated.
func Deletion() *pdfremap.DocumentVersion {
	base := Base()
	version := &pdfremap.DocumentVersion{
		DocID:     DocID,
		VersionID: "v4-delete",
		CreatedAt: baseTime().AddDate(0, 0, 3),
		Pages: []pdfremap.Page{
			{Ordinal: 1, Paragraphs: base.Pages[0].Paragraphs},
			{Ordinal: 2, Paragraphs: base.Pages[1].Paragraphs},
		},
		References:  base.References,
		Conclusions: base.Conclusions,
	}
	pdfremap.EnsureFingerprints(version)
	return version
}

func shifted(paragraphs []pdfremap.Paragraph) []pdfremap.Paragraph {
	copy := append([]pdfremap.Paragraph(nil), paragraphs...)
	return copy
}

// Versions returns every fixture version for convenient registration.
func Versions() []*pdfremap.DocumentVersion {
	return []*pdfremap.DocumentVersion{Base(), Insertion(), Reorder(), Deletion(), Replacement()}
}
