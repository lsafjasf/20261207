package pdfremap

import "time"

// CompareVersions builds page fingerprints and paragraph mappings between
// oldVersion and newVersion, then resolves every reference. The function is
// pure: it never mutates its inputs and never touches the filesystem.
func CompareVersions(oldVersion, newVersion *DocumentVersion, decisions map[string]string) *MappingReport {
	oldCopy := cloneVersion(oldVersion)
	newCopy := cloneVersion(newVersion)
	EnsureFingerprints(oldCopy)
	EnsureFingerprints(newCopy)

	report := &MappingReport{
		DocID:       newCopy.DocID,
		FromVersion: oldCopy.VersionID,
		ToVersion:   newCopy.VersionID,
		GeneratedAt: time.Now().UTC(),
	}

	alloc := newAllocator(collectIDs(oldCopy, newCopy))
	matchPages(oldCopy, newCopy, alloc, report)
	anchorReuse := matchParagraphs(oldCopy, newCopy, alloc)
	resolveReferences(oldCopy, newCopy, anchorReuse, alloc, decisions, report)
	invalidateConclusions(oldCopy, newCopy, report)
	return report
}

// matchPages pairs pages by fingerprint. Inserted pages receive fresh ids and
// deleted pages are recorded; ordinal changes of matched pages are page moves.
func matchPages(oldVersion, newVersion *DocumentVersion, alloc *allocator, report *MappingReport) {
	oldByFP := map[string]Page{}
	oldTaken := map[string]bool{}
	for _, page := range oldVersion.Pages {
		oldByFP[page.Fingerprint] = page
	}

	for newIndex := range newVersion.Pages {
		newPage := &newVersion.Pages[newIndex]
		if oldPage, ok := oldByFP[newPage.Fingerprint]; ok && !oldTaken[newPage.Fingerprint] {
			oldTaken[newPage.Fingerprint] = true
			newPage.PageID = oldPage.PageID
			if oldPage.Ordinal != newPage.Ordinal {
				report.PageMoves = append(report.PageMoves, PageMove{
					PageID:     oldPage.PageID,
					OldOrdinal: oldPage.Ordinal,
					NewOrdinal: newPage.Ordinal,
				})
			}
			continue
		}
		newPage.PageID = alloc.pageID()
		report.NewPageIDs = append(report.NewPageIDs, newPage.PageID)
	}

	for _, oldPage := range oldVersion.Pages {
		if !oldTaken[oldPage.Fingerprint] {
			report.DeletedPageIDs = append(report.DeletedPageIDs, oldPage.PageID)
		}
	}
}
