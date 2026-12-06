package pdfremap

type anchorRequest struct {
	newParagraph *Paragraph
	page         *Page
	oldAnchor    string
	oldSource    string
}

// matchParagraphs pairs paragraphs globally by content fingerprint, so a
// paragraph keeps its anchor even when its page is renumbered or moved.
//
// Brand-new content always gets a fresh anchor. If that content explicitly
// asks to reuse an anchor from a paragraph that no longer exists, the request
// is parked for human confirmation instead of being applied automatically.
func matchParagraphs(oldVersion, newVersion *DocumentVersion, alloc *allocator) []anchorRequest {
	oldParaByFP := map[string]*Paragraph{}
	oldUsed := map[string]bool{}
	for pageIndex := range oldVersion.Pages {
		for paragraphIndex := range oldVersion.Pages[pageIndex].Paragraphs {
			paragraph := &oldVersion.Pages[pageIndex].Paragraphs[paragraphIndex]
			if _, exists := oldParaByFP[paragraph.Fingerprint]; !exists {
				oldParaByFP[paragraph.Fingerprint] = paragraph
			}
		}
	}

	var reuseRequests []anchorRequest
	for pageIndex := range newVersion.Pages {
		newPage := &newVersion.Pages[pageIndex]
		for paragraphIndex := range newPage.Paragraphs {
			paragraph := &newPage.Paragraphs[paragraphIndex]
			requested := paragraph.Anchor

			if oldParagraph, ok := oldParaByFP[paragraph.Fingerprint]; ok && !oldUsed[paragraph.Fingerprint] {
				oldUsed[paragraph.Fingerprint] = true
				paragraph.Anchor = oldParagraph.Anchor
				continue
			}

			paragraph.Anchor = alloc.anchor()
			if requested != "" && anchorExisted(oldVersion, requested) && !oldUsed[anchorFP(oldVersion, requested)] {
				reuseRequests = append(reuseRequests, anchorRequest{
					newParagraph: paragraph,
					page:         newPage,
					oldAnchor:    requested,
					oldSource:    "new_page_anchor_request",
				})
			}
		}
	}

	return reuseRequests
}

func anchorFP(version *DocumentVersion, anchor string) string {
	for pageIndex := range version.Pages {
		for paragraphIndex := range version.Pages[pageIndex].Paragraphs {
			paragraph := &version.Pages[pageIndex].Paragraphs[paragraphIndex]
			if paragraph.Anchor == anchor {
				return paragraph.Fingerprint
			}
		}
	}
	return ""
}

func anchorExisted(version *DocumentVersion, anchor string) bool {
	for pageIndex := range version.Pages {
		for paragraphIndex := range version.Pages[pageIndex].Paragraphs {
			if version.Pages[pageIndex].Paragraphs[paragraphIndex].Anchor == anchor {
				return true
			}
		}
	}
	return false
}

func collectIDs(versions ...*DocumentVersion) []string {
	var ids []string
	for _, version := range versions {
		for _, page := range version.Pages {
			ids = append(ids, page.PageID)
			for _, paragraph := range page.Paragraphs {
				ids = append(ids, paragraph.Anchor)
			}
		}
	}
	return ids
}
