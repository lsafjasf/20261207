package pdfremap

import "fmt"

// reviewKey builds a deterministic id for a review item so repeated
// comparisons of the same version pair upsert one entry instead of
// accumulating duplicates and losing prior human decisions.
func reviewKey(entry ReviewEntry) string {
	switch entry.Kind {
	case ReviewUnmappedReference:
		return fmt.Sprintf("unmapped|%s|%s|%s|%s|%s|%s",
			entry.DocID, entry.FromVersion, entry.ToVersion, entry.RefID, entry.Anchor, entry.OldLabel)
	default:
		return fmt.Sprintf("reuse|%s|%s|%s|%s|%s",
			entry.DocID, entry.FromVersion, entry.ToVersion, entry.Anchor, entry.Source)
	}
}
