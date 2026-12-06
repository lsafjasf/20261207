// Package domain defines the data model for the OCR correction service.
package domain

// Kinds of derived (downstream) content produced from text fragments.
const (
	KindSummary  = "summary"
	KindTable    = "table"
	KindCitation = "citation"
)

// Document groups the text fragments recognized by an OCR pass.
type Document struct {
	ID        string               `json:"id"`
	Title     string               `json:"title"`
	CreatedAt string               `json:"created_at"`
	UpdatedAt string               `json:"updated_at"`
	Fragments map[string]*Fragment `json:"fragments"`
}

// Fragment is an independently versioned piece of recognized text.
type Fragment struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	Version   int64  `json:"version"`
	UpdatedAt string `json:"updated_at"`
}

// Span points to a rune range inside a fragment.
type Span struct {
	FragmentID string `json:"fragment_id"`
	Start      int    `json:"start"`
	End        int    `json:"end"`
}

// TableCell is one cell of a table-derived rendering.
type TableCell struct {
	Col   string `json:"col"`
	Value string `json:"value"`
}

// TableRow is one row of a table-derived rendering.
type TableRow struct {
	Cells []TableCell `json:"cells"`
}

// Rendered carries the produced downstream payload. For tables, TableRows is
// populated; summary and citation use Text.
type Rendered struct {
	Text      string     `json:"text,omitempty"`
	TableRows []TableRow `json:"table_rows,omitempty"`
}

// Derived is downstream content (summary, table, citation) built from fragments.
// BasisVersion records the fragment versions it was rendered from; when any
// referenced fragment advances, Stale is set and the changed offsets are kept
// as diagnostic information until the next recompute.
type Derived struct {
	ID           string           `json:"id"`
	DocID        string           `json:"doc_id"`
	Kind         string           `json:"kind"`
	Title        string           `json:"title"`
	Depends      []Span           `json:"depends"`
	CellSpans    [][]Span         `json:"cell_spans,omitempty"`
	BasisVersion map[string]int64 `json:"basis_version"`
	Content      Rendered         `json:"content"`
	Stale        bool             `json:"stale"`
	ChangedDeps  []Span           `json:"changed_deps"`
	RecomputeCnt int64            `json:"recompute_count"`
	CreatedAt    string           `json:"created_at"`
	UpdatedAt    string           `json:"updated_at"`
}

// Change is one applied character correction, propagated by fragment/offset.
type Change struct {
	FragmentID string `json:"fragment_id"`
	Offset     int    `json:"offset"`
	OldChar    string `json:"old_char"`
	NewChar    string `json:"new_char"`
	Version    int64  `json:"version"`
	At         string `json:"at"`
}

// Lock freezes the canonical value at a fragment offset. Corrections whose new
// value differs from the locked value are rejected.
type Lock struct {
	FragmentID string `json:"fragment_id"`
	Offset     int    `json:"offset"`
	Value      string `json:"value"`
	Reason     string `json:"reason"`
	At         string `json:"at"`
}

// HistoryRecord is a deduplicated entry of the correction history archive.
type HistoryRecord struct {
	FragmentID  string `json:"fragment_id"`
	Offset      int    `json:"offset"`
	OldChar     string `json:"old_char"`
	NewChar     string `json:"new_char"`
	Occurrences int    `json:"occurrences"`
	FirstAt     string `json:"first_at"`
	LastAt      string `json:"last_at"`
}

// RetryRecord is a deduplicated entry of failed correction retries.
type RetryRecord struct {
	FragmentID string `json:"fragment_id"`
	Offset     int    `json:"offset"`
	OldChar    string `json:"old_char"`
	NewChar    string `json:"new_char"`
	Reason     string `json:"reason"`
	Retries    int    `json:"retries"`
	FirstAt    string `json:"first_at"`
	LastAt     string `json:"last_at"`
}

// HistoryFile is the on-disk archive of applied corrections.
type HistoryFile struct {
	Records []HistoryRecord `json:"records"`
}

// RetriesFile is the on-disk archive of failed correction attempts.
type RetriesFile struct {
	Records []RetryRecord `json:"records"`
}

// LocksFile is the on-disk archive of locked character values.
type LocksFile struct {
	Locks map[string]Lock `json:"locks"`
}
