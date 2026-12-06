package pdfremap

func cloneVersion(version *DocumentVersion) *DocumentVersion {
	clone := *version
	clone.Pages = make([]Page, len(version.Pages))
	for pageIndex, page := range version.Pages {
		clone.Pages[pageIndex] = page
		clone.Pages[pageIndex].Paragraphs = append([]Paragraph(nil), page.Paragraphs...)
	}
	clone.References = append([]Reference(nil), version.References...)
	clone.Conclusions = append([]Conclusion(nil), version.Conclusions...)
	return &clone
}
