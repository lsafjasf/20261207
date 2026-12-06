package main

import "time"

// Cell processing statuses.
const (
	StatusProcessed = "processed"
	StatusConfirmed = "confirmed"
)

// Revalidation entry statuses.
const (
	RevalRevalidated     = "revalidated"
	RevalSkippedConfirm  = "skipped_confirmed"
	RevalAngleUnchanged  = "angle_unchanged"
	revalDriftEpsilonRad = 0.05
)

// Evidence is one runtime proof tile for a cell recognition.
type Evidence struct {
	RunID        string    `json:"run_id"`
	At           time.Time `json:"at"`
	ArtifactPath string    `json:"artifact_path"`
	ArtifactB64  string    `json:"artifact_base64"`
	Factors      Factors   `json:"factors"`
	Flags        []string  `json:"flags"`
}

// Revalidation records what a reshoot did to one cell.
type Revalidation struct {
	RunID           string    `json:"run_id"`
	At              time.Time `json:"at"`
	MeanDriftPx     float64   `json:"mean_drift_px"`
	MaxDriftPx      float64   `json:"max_drift_px"`
	OldConfidence   float64   `json:"old_confidence"`
	NewConfidence   float64   `json:"new_confidence"`
	OldDigit        int       `json:"old_digit"`
	NewDigit        int       `json:"new_digit"`
	ConfidenceDelta float64   `json:"confidence_delta"`
	AngleRad        float64   `json:"angle_rad"`
	Status          string    `json:"status"`
}

// Cell is one recognized table cell. Source keeps the original
// (pre-rectification) corner coordinates in the captured image.
type Cell struct {
	Row                 int            `json:"row"`
	Col                 int            `json:"col"`
	Digit               int            `json:"digit"`
	Confidence          float64        `json:"confidence"`
	Status              string         `json:"status"`
	Source              []Point        `json:"source"`
	Evidence            []Evidence     `json:"evidence"`
	RevalidationHistory []Revalidation `json:"revalidation_history"`
	UpdatedAt           time.Time      `json:"updated_at"`
}

// ReshootLog is the session-level audit of one reshoot run: it keeps
// the drift range, per-cell processing status counts and the resource
// lease that authorized the run.
type ReshootLog struct {
	RunID            string    `json:"run_id"`
	At               time.Time `json:"at"`
	OldAngleRad      float64   `json:"old_angle_rad"`
	NewAngleRad      float64   `json:"new_angle_rad"`
	AngleChanged     bool      `json:"angle_changed"`
	MeanDriftPx      float64   `json:"mean_drift_px"`
	MaxDriftPx       float64   `json:"max_drift_px"`
	LeaseToken       string    `json:"lease_token"`
	CellsRevalidated int       `json:"cells_revalidated"`
	CellsSkipped     int       `json:"cells_skipped_confirmed"`
}

// Session is one photographed table under recognition.
type Session struct {
	ID            string       `json:"id"`
	Rows          int          `json:"rows"`
	Cols          int          `json:"cols"`
	CellPx        int          `json:"cell_px"`
	AngleRad      float64      `json:"angle_rad"`
	Revision      int          `json:"revision"`
	Table         []Point      `json:"table"`
	Cells         []*Cell      `json:"cells"`
	CellsDetailed []*Cell      `json:"cells_detailed"`
	Reshoots      []ReshootLog `json:"reshoots,omitempty"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at"`

	truth [][]int // mock ground truth, persisted separately
}

// CellAt returns the cell at (row,col) or nil.
func (s *Session) CellAt(row, col int) *Cell {
	for _, c := range s.Cells {
		if c.Row == row && c.Col == col {
			return c
		}
	}
	return nil
}

// Lease authorizes mutating operations on one resource for a TTL.
type Lease struct {
	Token     string    `json:"token"`
	Resource  string    `json:"resource"`
	Owner     string    `json:"owner"`
	GrantedAt time.Time `json:"granted_at"`
	ExpiresAt time.Time `json:"expires_at"`
	TTLMs     int64     `json:"ttl_ms"`
}

// Valid reports whether the lease is usable for resource now.
func (l *Lease) Valid(resource string, now time.Time) error {
	if l == nil {
		return errLeaseNotFound
	}
	if now.After(l.ExpiresAt) {
		return errLeaseExpired
	}
	if l.Resource != resource {
		return errLeaseResource
	}
	return nil
}
