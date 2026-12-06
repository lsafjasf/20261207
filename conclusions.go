package pdfremap

// invalidateConclusions marks every conclusion whose bound page disappeared
// in the new version. Deleting a page must invalidate its conclusions.
func invalidateConclusions(oldVersion, newVersion *DocumentVersion, report *MappingReport) {
	surviving := map[string]bool{}
	for _, page := range newVersion.Pages {
		surviving[page.PageID] = true
	}
	for _, conclusion := range oldVersion.Conclusions {
		if !surviving[conclusion.PageID] {
			report.InvalidatedConclusions = append(report.InvalidatedConclusions, ConclusionInvalidation{
				ConclusionID: conclusion.ID,
				PageID:       conclusion.PageID,
				Reason:       "page_deleted",
			})
		}
	}
}
