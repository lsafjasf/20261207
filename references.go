package pdfremap

import (
	"fmt"
	"time"
)

func resolveReferences(oldVersion, newVersion *DocumentVersion,
	reuseRequests []anchorRequest, alloc *allocator, decisions map[string]string, report *MappingReport) {

	now := time.Now().UTC()
	newLocations := indexLocations(newVersion)
	approvedReuse := map[string]bool{}

	// Apply confirmed anchor-reuse decisions first; rejected requests keep
	// the fresh anchor already allocated by the matcher.
	reuseByAnchor := map[string]anchorRequest{}
	reuseReviewByAnchor := map[string]ReviewEntry{}
	for _, request := range reuseRequests {
		entry := ReviewEntry{
			Kind:        ReviewAnchorReuse,
			Status:      StatusAnchorReuse,
			Decision:    DecisionPending,
			DocID:       newVersion.DocID,
			FromVersion: oldVersion.VersionID,
			ToVersion:   newVersion.VersionID,
			Anchor:      request.oldAnchor,
			Source:      request.oldSource,
			CreatedAt:   now,
		}
		entry.ReviewID = reviewKey(entry)
		switch decisions[entry.ReviewID] {
		case DecisionApproved:
			entry.Decision = DecisionApproved
			resolved := now
			entry.ResolvedAt = &resolved
			request.newParagraph.Anchor = request.oldAnchor
			newLocations = indexLocations(newVersion)
			approvedReuse[request.oldAnchor] = true
		case DecisionRejected:
			entry.Decision = DecisionRejected
			resolved := now
			entry.ResolvedAt = &resolved
		}
		reuseByAnchor[request.oldAnchor] = request
		reuseReviewByAnchor[request.oldAnchor] = entry
		report.ReviewEntries = append(report.ReviewEntries, entry)
	}

	citationCount := 0
	for _, reference := range oldVersion.References {
		result := ReferenceResult{
			RefID:    reference.RefID,
			Kind:     reference.Kind,
			Caller:   reference.Caller,
			OldLabel: reference.OldLabel,
			OldLocation: Location{
				PageOrdinal: reference.OldPageOrd,
				Anchor:      reference.Anchor,
			},
		}

		if approvedReuse[reference.Anchor] {
			location := newLocations[reference.Anchor]
			result.Status = StatusConfirmedKeep
			result.NewLocation = &location
			result.NewLabel = reference.OldLabel
			result.ReviewID = reuseReviewByAnchor[reference.Anchor].ReviewID
			result.Reason = "human confirmed reuse of old anchor"
		} else if location, ok := newLocations[reference.Anchor]; ok {
			result.Status = StatusMapped
			result.NewLocation = &location
			if reference.Kind == "citation" {
				citationCount++
			}
			result.NewLabel = renderLabel(reference.Kind, location, citationCount)
		} else if _, requested := reuseByAnchor[reference.Anchor]; requested {
			entry := reuseReviewByAnchor[reference.Anchor]
			result.Status = StatusAnchorReuse
			result.ReviewID = entry.ReviewID
			result.Reason = "new page requests old anchor; human confirmation required"
			if entry.Decision == DecisionApproved {
				result.Status = StatusConfirmedKeep
				if location, ok := newLocations[reference.Anchor]; ok {
					result.NewLocation = &location
					result.NewLabel = reference.OldLabel
				}
			} else {
				result.NewLabel = reference.OldLabel
			}
		} else {
			result.Status = StatusUnmapped
			result.NewLabel = reference.OldLabel
			result.Reason = "target paragraph missing in new version; old value retained"
			entry := ReviewEntry{
				Kind:        ReviewUnmappedReference,
				Status:      StatusUnmapped,
				Decision:    DecisionPending,
				DocID:       newVersion.DocID,
				FromVersion: oldVersion.VersionID,
				ToVersion:   newVersion.VersionID,
				RefID:       reference.RefID,
				Caller:      reference.Caller,
				Anchor:      reference.Anchor,
				OldLabel:    reference.OldLabel,
				Source:      reference.Caller,
				CreatedAt:   now,
			}
			entry.ReviewID = reviewKey(entry)
			result.ReviewID = entry.ReviewID
			report.ReviewEntries = append(report.ReviewEntries, entry)
		}

		report.ReferenceResults = append(report.ReferenceResults, result)
	}
}

func indexLocations(version *DocumentVersion) map[string]Location {
	locations := map[string]Location{}
	for _, page := range version.Pages {
		footnoteOrdinal := 0
		for _, paragraph := range page.Paragraphs {
			if paragraph.Kind == "footnote" {
				footnoteOrdinal++
			}
			locations[paragraph.Anchor] = Location{
				PageOrdinal:     page.Ordinal,
				Anchor:          paragraph.Anchor,
				FootnoteOrdinal: footnoteOrdinal,
			}
		}
	}
	return locations
}

func renderLabel(kind string, location Location, citationCount int) string {
	switch kind {
	case "page":
		return fmt.Sprintf("p%d", location.PageOrdinal)
	case "footnote":
		return fmt.Sprintf("p%d.fn%d", location.PageOrdinal, location.FootnoteOrdinal)
	default:
		return fmt.Sprintf("[%d]", citationCount)
	}
}
