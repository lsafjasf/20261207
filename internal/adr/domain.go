package adr

import "time"

// Status is the lifecycle state of a decision version.
type Status string

const (
	StatusProposed   Status = "proposed"
	StatusAccepted   Status = "accepted"
	StatusSuperseded Status = "superseded"
	StatusDeprecated Status = "deprecated"
)

func (s Status) Valid() bool {
	switch s {
	case StatusProposed, StatusAccepted, StatusSuperseded, StatusDeprecated:
		return true
	}
	return false
}

// Option is an alternative architecture option considered for a decision.
type Option struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Pros    string `json:"pros,omitempty"`
	Cons    string `json:"cons,omitempty"`
	Risk    string `json:"risk,omitempty"`
	Summary string `json:"summary,omitempty"`
	Chosen  bool   `json:"chosen"`
}

// Snapshot is an immutable version of a decision.
type Snapshot struct {
	Version      int       `json:"version"`
	Title        string    `json:"title"`
	Context      string    `json:"context"`
	Decision     string    `json:"decision"`
	Consequences string    `json:"consequences"`
	Status       Status    `json:"status"`
	Options      []Option  `json:"options,omitempty"`
	References   []string  `json:"references,omitempty"`
	CreatedAt    time.Time `json:"createdAt"`
	Reason       string    `json:"reason,omitempty"`
}

// FieldDiff records the scope of change between two versions.
type FieldDiff struct {
	Field  string      `json:"field"`
	Before interface{} `json:"before"`
	After  interface{} `json:"after"`
}

// HistoryEvent is an append-only record; history is never deleted.
type HistoryEvent struct {
	Kind        string      `json:"kind"`
	Message     string      `json:"message"`
	Reason      string      `json:"reason,omitempty"`
	BatchID     string      `json:"batchId,omitempty"`
	OperationID string      `json:"operationId,omitempty"`
	FromStatus  Status      `json:"fromStatus,omitempty"`
	ToStatus    Status      `json:"toStatus,omitempty"`
	Diffs       []FieldDiff `json:"diffs,omitempty"`
	At          time.Time   `json:"at"`
}

// Decision is the aggregate root persisted per ID.
type Decision struct {
	ID           string         `json:"id"`
	Current      int            `json:"current"`
	Versions     []Snapshot     `json:"versions"`
	History      []HistoryEvent `json:"history"`
	DeprecatedAt *time.Time     `json:"deprecatedAt,omitempty"`
}

func (d *Decision) Latest() Snapshot {
	return d.Versions[d.Current-1]
}

// ReferenceView shows a referenced decision together with its current state.
type ReferenceView struct {
	ID         string `json:"id"`
	Title      string `json:"title"`
	Version    int    `json:"version"`
	Status     Status `json:"status"`
	Historical bool   `json:"historical"`
	Link       string `json:"link"`
}

// GraphNode is a decision version in the relationship graph.
type GraphNode struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
	Title   string `json:"title"`
	Status  Status `json:"status"`
	Current bool   `json:"current"`
}

// GraphEdge links two decision versions.
type GraphEdge struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Type   string `json:"type"`
	Status Status `json:"status,omitempty"`
}

// Graph is the full relationship graph across decisions.
type Graph struct {
	Nodes []GraphNode `json:"nodes"`
	Edges []GraphEdge `json:"edges"`
}
