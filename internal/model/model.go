package model

import "time"

// Aggregation levels, coarse to fine. A field that declares MinGrain=Day
// may only be used in queries whose grouping granularity is Day or finer.
const (
	GrainTotal = "total" // no time dimension, whole-query aggregation
	GrainHour  = "hour"
	GrainDay   = "day"
	GrainMonth = "month"
)

// grainRank maps a grain to a coarseness rank; smaller number = coarser.
var grainRank = map[string]int{
	GrainTotal: 0,
	GrainMonth: 1,
	GrainDay:   2,
	GrainHour:  3,
}

// GrainAtLeast reports whether grain is equal to or finer than required.
func GrainAtLeast(grain, required string) bool {
	g, ok1 := grainRank[grain]
	r, ok2 := grainRank[required]
	if !ok1 || !ok2 {
		return false
	}
	return g >= r
}

// GrainName is the human readable label used in traces and explanations.
var GrainName = map[string]string{
	GrainTotal: "全局聚合",
	GrainMonth: "按月",
	GrainDay:   "按天",
	GrainHour:  "按小时",
}

const (
	KindDimension = "dimension"
	KindMeasure   = "measure"
)

// Query lifecycle statuses.
const (
	StatusDraft        = "draft"
	StatusNeedsClarify = "needs_clarification"
	StatusVerified     = "verified"
	StatusStale        = "stale"
	StatusDenied       = "denied"
)

// Field describes one business field and its governance metadata.
type Field struct {
	Name       string   `json:"name"`
	Column     string   `json:"column"`
	Kind       string   `json:"kind"`
	DataType   string   `json:"dataType"`
	Aliases    []string `json:"aliases"`
	MinGrain   string   `json:"minGrain,omitempty"`
	Roles      []string `json:"roles"`
	Version    int      `json:"version"`
	Deprecated bool     `json:"deprecated,omitempty"`
}

// Table is a queryable table and its field set.
type Table struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases"`
	TimeCol string   `json:"timeColumn"`
	Fields  []*Field `json:"fields"`
	Version int      `json:"version"`
}

// Field resolves a field by business name within the table.
func (t *Table) Field(name string) *Field {
	for _, f := range t.Fields {
		if f.Name == name {
			return f
		}
	}
	return nil
}

// Catalog is the full governed schema snapshot.
type Catalog struct {
	SchemaVersion string   `json:"schemaVersion"`
	Tables        []*Table `json:"tables"`
	UpdatedAt     string   `json:"updatedAt"`
}

// Table resolves a table by name.
func (c *Catalog) Table(name string) *Table {
	for _, t := range c.Tables {
		if t.Name == name {
			return t
		}
	}
	return nil
}

// FindTable resolves a table name or alias.
func (c *Catalog) FindTable(token string) *Table {
	for _, t := range c.Tables {
		if t.Name == token {
			return t
		}
		for _, a := range t.Aliases {
			if a == token {
				return t
			}
		}
	}
	return nil
}

// Mention records one natural-language token and how it was mapped.
type Mention struct {
	Text      string  `json:"text"`
	FieldName string  `json:"fieldName,omitempty"`
	Table     string  `json:"table,omitempty"`
	Score     float64 `json:"score"`
	MatchedOn string  `json:"matchedOn"` // exact_name, exact_alias, token_overlap, none
}

// TimeRange is a resolved time window expressed in literal SQL bounds.
type TimeRange struct {
	Raw   string `json:"raw"`
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
	Expr  string `json:"expr,omitempty"` // e.g. d.order_date BETWEEN ? AND ?
}

// Intent is the structured meaning extracted from a natural-language request.
type Intent struct {
	RawQuestion string     `json:"rawQuestion"`
	Table       string     `json:"table"`
	Grain       string     `json:"grain"`
	Measures    []string   `json:"measures"`
	Dimensions  []string   `json:"dimensions"`
	Filters     []string   `json:"filters"` // raw filter phrases
	TimeRange   *TimeRange `json:"timeRange,omitempty"`
	Mentions    []Mention  `json:"mentions"`
	MinScore    float64    `json:"minScore"`
}

// Cost is a deterministic, explainable optimizer estimate.
type Cost struct {
	Strategy string  `json:"strategy"`
	Rows     float64 `json:"estimatedRows"`
	IO       float64 `json:"estimatedIO"`
	CPU      float64 `json:"estimatedCPU"`
	Total    float64 `json:"totalCost"`
	Formula  string  `json:"formula"`
}

// Plan is one candidate execution plan produced by the local mock planner.
type Plan struct {
	ID        string   `json:"id"`
	Strategy  string   `json:"strategy"`
	SQL       string   `json:"sql"`
	Cost      Cost     `json:"cost"`
	UsesIndex []string `json:"usesIndex"`
	FullScan  bool     `json:"fullScan"`
}

// Verification captures the governed checks for a query.
type Verification struct {
	SchemaVersion string       `json:"schemaVersion"`
	Valid         bool         `json:"valid"`
	Stale         bool         `json:"stale"`
	Errors        []string     `json:"errors"`
	Warnings      []string     `json:"warnings"`
	FieldChecks   []FieldCheck `json:"fieldChecks"`
	CheckedAt     string       `json:"checkedAt"`
}

// FieldCheck records permission and aggregation-level evidence per field.
type FieldCheck struct {
	Field      string   `json:"field"`
	Column     string   `json:"column"`
	Kind       string   `json:"kind"`
	Roles      []string `json:"requiredRoles"`
	Permitted  bool     `json:"permitted"`
	GrainOK    bool     `json:"grainOk"`
	QueryGrain string   `json:"queryGrain"`
	MinGrain   string   `json:"minGrain,omitempty"`
	Reasons    []string `json:"reasons"`
}

// TraceStep is one auditable processing stage.
type TraceStep struct {
	Stage  string      `json:"stage"`
	At     string      `json:"at"`
	Input  interface{} `json:"input,omitempty"`
	Output interface{} `json:"output,omitempty"`
	Notes  string      `json:"notes,omitempty"`
}

// Trace is the full processing trail for one request.
type Trace struct {
	TraceID   string      `json:"traceId"`
	StartedAt string      `json:"startedAt"`
	Steps     []TraceStep `json:"steps"`
}

// Query is the editable, re-verifiable artifact produced for a question.
type Query struct {
	ID            string       `json:"id"`
	Question      string       `json:"question"`
	EditableSQL   string       `json:"editableSql"`
	Intent        *Intent      `json:"intent"`
	Plans         []Plan       `json:"plans"`
	SelectedPlan  string       `json:"selectedPlanId"`
	Verification  Verification `json:"verification"`
	Trace         *Trace       `json:"trace"`
	SchemaVersion string       `json:"schemaVersion"`
	CatalogHash   string       `json:"catalogHash"`
	Roles         []string     `json:"roles"`
	Status        string       `json:"status"` // draft, needs_clarification, verified, stale, denied
	CreatedAt     string       `json:"createdAt"`
	UpdatedAt     string       `json:"updatedAt"`
}

// Snapshot stores a mock execution result alongside the plan that produced it.
type Snapshot struct {
	SnapshotID    string           `json:"snapshotId"`
	QueryID       string           `json:"queryId"`
	PlanID        string           `json:"planId"`
	SQL           string           `json:"sql"`
	SchemaVersion string           `json:"schemaVersion"`
	Roles         []string         `json:"roles"`
	Rows          []map[string]any `json:"rows"`
	RowCount      int              `json:"rowCount"`
	TookMillis    int64            `json:"tookMillis"`
	CreatedAt     string           `json:"createdAt"`
}

// Diff captures what changed between two versions of a query or snapshot.
type Diff struct {
	FromVersion   string   `json:"fromVersion"`
	ToVersion     string   `json:"toVersion"`
	ChangedAt     string   `json:"changedAt"`
	Reason        string   `json:"reason"`
	SQLChanged    bool     `json:"sqlChanged"`
	FieldsAdded   []string `json:"fieldsAdded"`
	FieldsRemoved []string `json:"fieldsRemoved"`
	CostDelta     *float64 `json:"costDelta,omitempty"`
	Notes         []string `json:"notes"`
}

// ArchiveRecord is the JSON file payload written to data/archive.
type ArchiveRecord struct {
	RecordID      string      `json:"recordId"`
	Kind          string      `json:"kind"` // query, snapshot, revalidation, diff
	At            string      `json:"at"`
	SchemaVersion string      `json:"schemaVersion"`
	Payload       interface{} `json:"payload"`
	Diff          *Diff       `json:"diff,omitempty"`
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339Nano) }

// NowUTC exposes a consistent timestamp helper across packages.
func NowUTC() string { return nowUTC() }
