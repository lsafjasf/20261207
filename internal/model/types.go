package model

import "time"

// Severity is the inherent breakage severity of a deprecated symbol.
type Severity string

const (
	SeverityHigh   Severity = "high"
	SeverityMedium Severity = "medium"
	SeverityLow    Severity = "low"
)

// DeprecatedItem describes one deprecated Go 1.24 standard library symbol
// that the scanner looks for.
type DeprecatedItem struct {
	Symbol       string   `json:"symbol"`
	Package      string   `json:"package"`
	Kind         string   `json:"kind"`
	DeprecatedIn string   `json:"deprecatedIn"`
	RemovedHint  string   `json:"removedHint"`
	Severity     Severity `json:"severity"`
	MinGoVersion string   `json:"minGoVersion"`
	Replacement  string   `json:"replacement"`
	Notes        string   `json:"notes"`
}

// Project is a service enrolled in the deprecation program.
type Project struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Owner    string `json:"owner"`
	Team     string `json:"team"`
	GoVer    string `json:"goVersion"`
	RootPath string `json:"rootPath"`
}

// VersionSample is one multi-version usage record fetched from the local mock.
// Unknown fields are never declared here: they flow into Unknown and the
// pending review store instead of being silently dropped.
type VersionSample struct {
	SampleID   string         `json:"sampleId"`
	ProjectID  string         `json:"projectId"`
	SDKVersion string         `json:"sdkVersion"`
	GoVersion  string         `json:"goVersion"`
	CallVolume int64          `json:"callVolume"`
	ObservedAt time.Time      `json:"observedAt"`
	Unknown    map[string]any `json:"unknown,omitempty"`
}

// UsagePoint is a single deprecated usage hit inside a scanned source file.
type UsagePoint struct {
	ProjectID string `json:"projectId"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	Package   string `json:"package"`
	Symbol    string `json:"symbol"`
	Selector  string `json:"selector"`
}

// ProjectImpact aggregates scan + mock evidence for one project.
type ProjectImpact struct {
	ProjectID    string         `json:"projectId"`
	Name         string         `json:"name"`
	Owner        string         `json:"owner"`
	Team         string         `json:"team"`
	GoVersion    string         `json:"goVersion"`
	UsagePoints  []UsagePoint   `json:"usagePoints"`
	Distinct     map[string]int `json:"distinctSymbols"`
	TotalCalls   int64          `json:"totalCalls"`
	Versions     []string       `json:"versions"`
	MaxSeverity  Severity       `json:"maxSeverity"`
	RiskScore    int            `json:"riskScore"`
	RiskLevel    string         `json:"riskLevel"`
	UpgradeBlock string         `json:"upgradeBlock"`
}

// Batch groups impacted projects for one notification round.
type Batch struct {
	ID           string    `json:"id"`
	Tier         string    `json:"tier"`
	Owner        string    `json:"owner"`
	SDKVersion   string    `json:"sdkVersion"`
	RiskLevel    string    `json:"riskLevel"`
	ProjectIDs   []string  `json:"projectIds"`
	ProjectCount int       `json:"projectCount"`
	TotalCalls   int64     `json:"totalCalls"`
	Notified     bool      `json:"notified"`
	CreatedAt    time.Time `json:"createdAt"`
}

// Receipt is the notification acknowledgement snapshot.
type Receipt struct {
	ID          string    `json:"id"`
	BatchID     string    `json:"batchId"`
	ProjectID   string    `json:"projectId"`
	Owner       string    `json:"owner"`
	Channel     string    `json:"channel"`
	NotifiedAt  time.Time `json:"notifiedAt"`
	RemindCount int       `json:"remindCount"`
	Status      string    `json:"status"`
	SnapshotAt  time.Time `json:"snapshotAt"`
}

// Approval is an exception approval. Old values are retained on every
// revision in History instead of being overwritten.
type Approval struct {
	ID        string             `json:"id"`
	ProjectID string             `json:"projectId"`
	Symbol    string             `json:"symbol"`
	Reason    string             `json:"reason"`
	Status    string             `json:"status"`
	ExpiresAt time.Time          `json:"expiresAt"`
	History   []ApprovalRevision `json:"history"`
	UpdatedAt time.Time          `json:"updatedAt"`
}

// ApprovalRevision captures the previous full value set before a change.
type ApprovalRevision struct {
	Reason    string    `json:"reason"`
	Status    string    `json:"status"`
	ExpiresAt time.Time `json:"expiresAt"`
	ChangedAt time.Time `json:"changedAt"`
}

// PendingField holds an unrecognized field for manual confirmation. Nothing is
// discarded: the raw record stays attached for reconciliation.
type PendingField struct {
	ID        string         `json:"id"`
	Source    string         `json:"source"`
	RecordID  string         `json:"recordId"`
	FieldPath string         `json:"fieldPath"`
	Value     any            `json:"value"`
	RawRecord map[string]any `json:"rawRecord"`
	Status    string         `json:"status"`
	FoundAt   time.Time      `json:"foundAt"`
}

// GateReport is the final decommission decision.
type GateReport struct {
	GeneratedAt       time.Time `json:"generatedAt"`
	TotalProjects     int       `json:"totalProjects"`
	MigratedProjects  []string  `json:"migratedProjects"`
	BlockingProjects  []string  `json:"blockingProjects"`
	ExceptionProjects []string  `json:"exceptionProjects"`
	CanDecommission   bool      `json:"canDecommission"`
	Reason            string    `json:"reason"`
}
