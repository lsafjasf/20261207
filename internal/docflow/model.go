package docflow

import "time"

// Stage is the pipeline position of a document.
type Stage string

const (
	StageLayout  Stage = "layout"
	StageExtract Stage = "extract"
	StageMerge   Stage = "merge"
	StageReview  Stage = "review"
	StageLocked  Stage = "locked"
)

// BlockType enumerates the separately extracted page elements.
type BlockType string

const (
	BlockLayout   BlockType = "layout"
	BlockTable    BlockType = "table"
	BlockFootnote BlockType = "footnote"
)

// BBox is the original-image position of a page element.
type BBox struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Cell is one table cell.
type Cell struct {
	Row  int    `json:"row"`
	Col  int    `json:"col"`
	Text string `json:"text"`
}

// Ref points at another block and carries the coordinate that must move
// together with its target (footnote anchors, cross-page table links).
type Ref struct {
	BlockID    string `json:"blockId"`
	Kind       string `json:"kind"`
	SourceBBox BBox   `json:"sourceBBox"`
	TargetBBox BBox   `json:"targetBBox"`
}

// Block is one page element with its reading order and geometry.
type Block struct {
	ID       string    `json:"id"`
	Page     int       `json:"page"`
	Type     BlockType `json:"type"`
	Text     string    `json:"text"`
	BBox     BBox      `json:"bbox"`
	Order    int       `json:"order"`
	ColumnID string    `json:"columnId,omitempty"`
	TableID  string    `json:"tableId,omitempty"`
	Version  int       `json:"version"`
	Refs     []Ref     `json:"refs,omitempty"`
	Cells    []Cell    `json:"cells,omitempty"`
}

// Column describes one geometric column on a page.
type Column struct {
	ID   string `json:"id"`
	Page int    `json:"page"`
	BBox BBox   `json:"bbox"`
}

// Confirm marks a block as human-confirmed.
type Confirm struct {
	At      time.Time `json:"at"`
	By      string    `json:"by"`
	Version int       `json:"version"`
}

// LockResult keeps the locked snapshot metadata; old values are retained.
type LockResult struct {
	At              time.Time `json:"at"`
	By              string    `json:"by"`
	AnalysisVersion int       `json:"analysisVersion"`
	ImageLocation   string    `json:"imageLocation"`
	ResultLocation  string    `json:"resultLocation"`
	BlockCount      int       `json:"blockCount"`
}

// Document is the persisted aggregate for one scanned source.
type Document struct {
	ID              string             `json:"id"`
	Source          string             `json:"source"`
	Stage           Stage              `json:"stage"`
	AnalysisVersion int                `json:"analysisVersion"`
	ImageLocation   string             `json:"imageLocation"`
	ResultLocation  string             `json:"resultLocation"`
	Blocks          []Block            `json:"blocks"`
	Columns         []Column           `json:"columns"`
	Confirmed       map[string]Confirm `json:"confirmed"`
	Locked          *LockResult        `json:"locked,omitempty"`
	History         []Event            `json:"history"`
	CreatedAt       time.Time          `json:"createdAt"`
	UpdatedAt       time.Time          `json:"updatedAt"`
}

// Event records a mutating pipeline step for the audit trail.
type Event struct {
	At      time.Time `json:"at"`
	Actor   string    `json:"actor"`
	Action  string    `json:"action"`
	Detail  string    `json:"detail,omitempty"`
	Version int       `json:"version"`
}
