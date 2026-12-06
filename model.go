package pdfremap

import "time"

// Reference processing states.
const (
	StatusMapped        = "mapped"         // target found and moved to the new location
	StatusUnmapped      = "unmapped"       // target lost; old value retained pending review
	StatusAnchorReuse   = "anchor_reuse"   // new content requests an old anchor; needs confirmation
	StatusConfirmedKeep = "confirmed_keep" // human review confirmed retaining the old value
)

// Review entry kinds.
const (
	ReviewUnmappedReference = "unmapped_reference"
	ReviewAnchorReuse       = "anchor_reuse"
)

// Review decisions.
const (
	DecisionPending  = "pending"
	DecisionRejected = "rejected"
	DecisionApproved = "approved"
)

// Paragraph is a content block on a page. Kind is "text" or "footnote".
type Paragraph struct {
	Anchor      string `json:"anchor"`
	Kind        string `json:"kind"`
	Fingerprint string `json:"fingerprint"`
	Text        string `json:"text"`
}

// Page is a single PDF page inside a document version.
type Page struct {
	PageID      string      `json:"pageId"`
	Ordinal     int         `json:"ordinal"`
	Fingerprint string      `json:"fingerprint"`
	Paragraphs  []Paragraph `json:"paragraphs"`
}

// DocumentVersion is an immutable snapshot of a document.
type DocumentVersion struct {
	DocID       string    `json:"docId"`
	VersionID   string    `json:"versionId"`
	CreatedAt   time.Time `json:"createdAt"`
	Pages       []Page    `json:"pages"`
	References  []Reference
	Conclusions []Conclusion
}

// Reference is a page number, footnote or citation whose target is a paragraph.
type Reference struct {
	RefID      string `json:"refId"`
	Kind       string `json:"kind"` // page | footnote | citation
	Caller     string `json:"caller"`
	OldLabel   string `json:"oldLabel"`
	Anchor     string `json:"anchor"`
	OldPageOrd int    `json:"oldPageOrdinal"`
}

// Conclusion is a derived statement bound to a page; it dies with the page.
type Conclusion struct {
	ID        string `json:"id"`
	PageID    string `json:"pageId"`
	Statement string `json:"statement"`
}

// Location describes where an anchor lives in a version.
type Location struct {
	PageOrdinal     int    `json:"pageOrdinal"`
	Anchor          string `json:"anchor"`
	FootnoteOrdinal int    `json:"footnoteOrdinal"`
}

// ReferenceResult is the new position computed for one reference.
type ReferenceResult struct {
	RefID       string    `json:"refId"`
	Kind        string    `json:"kind"`
	Caller      string    `json:"caller"`
	Status      string    `json:"status"`
	OldLabel    string    `json:"oldLabel"`
	NewLabel    string    `json:"newLabel,omitempty"`
	OldLocation Location  `json:"oldLocation"`
	NewLocation *Location `json:"newLocation,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	ReviewID    string    `json:"reviewId,omitempty"`
}

// ReviewEntry is persisted to JSON for human handling.
type ReviewEntry struct {
	ReviewID    string     `json:"reviewId"`
	Kind        string     `json:"kind"`
	Status      string     `json:"status"`
	Decision    string     `json:"decision"`
	DocID       string     `json:"docId"`
	FromVersion string     `json:"fromVersion"`
	ToVersion   string     `json:"toVersion"`
	RefID       string     `json:"refId,omitempty"`
	Caller      string     `json:"caller,omitempty"`
	Anchor      string     `json:"anchor"`
	OldLabel    string     `json:"oldLabel,omitempty"`
	Source      string     `json:"source"`
	CreatedAt   time.Time  `json:"createdAt"`
	ResolvedAt  *time.Time `json:"resolvedAt,omitempty"`
	Note        string     `json:"note,omitempty"`
}

// ConclusionInvalidation records a conclusion that a deleted page invalidated.
type ConclusionInvalidation struct {
	ConclusionID string `json:"conclusionId"`
	PageID       string `json:"pageId"`
	Reason       string `json:"reason"`
}

// PageMove records an old -> new page ordinal for matched pages.
type PageMove struct {
	PageID     string `json:"pageId"`
	OldOrdinal int    `json:"oldOrdinal"`
	NewOrdinal int    `json:"newOrdinal"`
}

// MappingReport is the full result of comparing two versions.
type MappingReport struct {
	DocID                  string                   `json:"docId"`
	FromVersion            string                   `json:"fromVersion"`
	ToVersion              string                   `json:"toVersion"`
	ReferenceResults       []ReferenceResult        `json:"referenceResults"`
	ReviewEntries          []ReviewEntry            `json:"reviewEntries"`
	PageMoves              []PageMove               `json:"pageMoves"`
	DeletedPageIDs         []string                 `json:"deletedPageIds"`
	NewPageIDs             []string                 `json:"newPageIds"`
	InvalidatedConclusions []ConclusionInvalidation `json:"invalidatedConclusions"`
	GeneratedAt            time.Time                `json:"generatedAt"`
}

// ReviewFile is the on-disk JSON envelope.
type ReviewFile struct {
	DocID   string        `json:"docId"`
	Entries []ReviewEntry `json:"entries"`
	SavedAt time.Time     `json:"savedAt"`
}
