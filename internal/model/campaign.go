package model

import "time"

const SchemaVersion = 1

// SourceFile is a content-addressed input to the code-version fingerprint.
type SourceFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

// CodeVersion is captured once per campaign and then reused for every
// attempt. A conclusion is only valid for the fingerprint it was bound to.
type CodeVersion struct {
	GitSHA               string       `json:"git_sha"`
	GitDirty             bool         `json:"git_dirty"`
	Fingerprint          string       `json:"fingerprint"`
	FingerprintAlgorithm string       `json:"fingerprint_algorithm"`
	GoVersion            string       `json:"go_version"`
	ModuleDir            string       `json:"module_dir"`
	CapturedAt           time.Time    `json:"captured_at"`
	SourceFiles          []SourceFile `json:"source_files"`
}

type Caller struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type CampaignRequest struct {
	Caller  string  `json:"caller"`
	Target  string  `json:"target"`
	Runs    int     `json:"runs"`
	Profile Profile `json:"profile"`
	Note    string  `json:"note,omitempty"`
}

type Stat struct {
	Min    float64   `json:"min"`
	Max    float64   `json:"max"`
	Avg    float64   `json:"avg"`
	Values []float64 `json:"values"`
}

// Fluctuation is the cross-run comparison of inputs, clocks and locks.
type Fluctuation struct {
	Count       int            `json:"count"`
	Passed      int            `json:"passed"`
	Failed      int            `json:"failed"`
	PassRate    float64        `json:"pass_rate"`
	RandomValue Stat           `json:"random_value"`
	ObservedMS  Stat           `json:"observed_ms"`
	LockWaitMS  Stat           `json:"lock_wait_ms"`
	CauseCounts map[string]int `json:"cause_counts"`
	Signals     []string       `json:"signals"`
}

type HandlingEvent struct {
	At      time.Time `json:"at"`
	Type    string    `json:"type"`
	Actor   string    `json:"actor,omitempty"`
	Message string    `json:"message"`
}

type Handling struct {
	State   string          `json:"state"`
	History []HandlingEvent `json:"history"`
}

type Event struct {
	At      time.Time `json:"at"`
	Type    string    `json:"type"`
	Actor   string    `json:"actor,omitempty"`
	Message string    `json:"message"`
}

// Campaign is the persisted evidence document for one multi-run comparison.
type Campaign struct {
	SchemaVersion        int             `json:"schema_version"`
	ID                   string          `json:"id"`
	Target               string          `json:"target"`
	Caller               Caller          `json:"caller"`
	Note                 string          `json:"note,omitempty"`
	Status               string          `json:"status"`
	Verdict              string          `json:"verdict"`
	AutoPass             bool            `json:"auto_pass"`
	RequiresManualReview bool            `json:"requires_manual_review"`
	Request              CampaignRequest `json:"request"`
	CodeVersion          CodeVersion     `json:"code_version"`
	CreatedAt            time.Time       `json:"created_at"`
	StartedAt            time.Time       `json:"started_at"`
	CompletedAt          time.Time       `json:"completed_at"`
	Fluctuation          Fluctuation     `json:"fluctuation"`
	Attempts             []Attempt       `json:"attempts"`
	Handling             Handling        `json:"handling"`
	Events               []Event         `json:"events"`
	ArchiveDir           string          `json:"archive_dir"`
	ReceiptID            string          `json:"receipt_id"`
}

// Disposition is a human decision kept separate from the automatic verdict.
type Disposition struct {
	ID              string    `json:"id"`
	CampaignID      string    `json:"campaign_id"`
	Decision        string    `json:"decision"`
	Actor           string    `json:"actor"`
	Reason          string    `json:"reason"`
	RecordedAt      time.Time `json:"recorded_at"`
	AutoVerdict     string    `json:"auto_verdict"`
	HandlingState   string    `json:"handling_state"`
	CampaignSHA256  string    `json:"campaign_sha256"`
	CodeFingerprint string    `json:"code_fingerprint"`
}

type Receipt struct {
	Algorithm      string            `json:"algorithm"`
	ReceiptID      string            `json:"receipt_id"`
	CampaignID     string            `json:"campaign_id"`
	ArchivePath    string            `json:"archive_path"`
	CampaignSHA256 string            `json:"campaign_sha256"`
	CampaignBytes  int64             `json:"campaign_bytes"`
	AttemptSHA256  map[string]string `json:"attempt_sha256"`
	AttemptBytes   map[string]int64  `json:"attempt_bytes"`
	CreatedAt      time.Time         `json:"created_at"`
}

type IndexEntry struct {
	ID              string    `json:"id"`
	Target          string    `json:"target"`
	Caller          string    `json:"caller"`
	Status          string    `json:"status"`
	Verdict         string    `json:"verdict"`
	CodeFingerprint string    `json:"code_fingerprint"`
	CreatedAt       time.Time `json:"created_at"`
	CompletedAt     time.Time `json:"completed_at"`
	Runs            int       `json:"runs"`
	Passed          int       `json:"passed"`
	Failed          int       `json:"failed"`
	ArchiveDir      string    `json:"archive_dir"`
	ReceiptID       string    `json:"receipt_id"`
	CampaignSHA256  string    `json:"campaign_sha256"`
	ReceiptSHA256   string    `json:"receipt_sha256"`
	HandlingState   string    `json:"handling_state"`
}

// Index is the append-only catalogue of historical snapshots.
type Index struct {
	Version   int          `json:"version"`
	UpdatedAt time.Time    `json:"updated_at"`
	Campaigns []IndexEntry `json:"campaigns"`
}

type CampaignVerification struct {
	CampaignID string `json:"campaign_id"`
	OK         bool   `json:"ok"`
	ReceiptOK  bool   `json:"receipt_ok"`
	AttemptsOK bool   `json:"attempts_ok"`
}

type Verification struct {
	OK               bool                   `json:"ok"`
	ArchiveRoot      string                 `json:"archive_root"`
	CheckedCampaigns int                    `json:"checked_campaigns"`
	VerifiedAt       time.Time              `json:"verified_at"`
	Campaigns        []CampaignVerification `json:"campaigns"`
}

// Freshness is computed at read time and never rewrites archived verdicts.
type Freshness struct {
	Stale               bool   `json:"stale"`
	ArchivedFingerprint string `json:"archived_fingerprint"`
	CurrentFingerprint  string `json:"current_fingerprint"`
	Reason              string `json:"reason"`
	EffectiveStatus     string `json:"effective_status"`
}

type AttemptRecordsReport struct {
	SchemaVersion int         `json:"schema_version"`
	GeneratedAt   time.Time   `json:"generated_at"`
	CodeVersion   CodeVersion `json:"code_version"`
	Records       []Attempt   `json:"records"`
}

type MinimalReproductionReport struct {
	SchemaVersion      int          `json:"schema_version"`
	GeneratedAt        time.Time    `json:"generated_at"`
	CampaignID         string       `json:"campaign_id"`
	CampaignVerdict    string       `json:"campaign_verdict"`
	AttemptIndex       int          `json:"attempt_index"`
	ArchiveCampaignDir string       `json:"archive_campaign_dir"`
	ReceiptID          string       `json:"receipt_id"`
	CodeVersion        CodeVersion  `json:"code_version"`
	Reproduction       Reproduction `json:"reproduction"`
}

type CampaignSummary struct {
	ID            string         `json:"id"`
	Verdict       string         `json:"verdict"`
	Status        string         `json:"status"`
	Runs          int            `json:"runs"`
	Passed        int            `json:"passed"`
	Failed        int            `json:"failed"`
	CauseCounts   map[string]int `json:"cause_counts"`
	HandlingState string         `json:"handling_state"`
	Dispositions  int            `json:"dispositions"`
	ReceiptID     string         `json:"receipt_id"`
	ArchiveDir    string         `json:"archive_dir"`
}

type VerificationReceiptReport struct {
	SchemaVersion int               `json:"schema_version"`
	GeneratedAt   time.Time         `json:"generated_at"`
	Command       string            `json:"command"`
	ArchiveRoot   string            `json:"archive_root"`
	ReportDir     string            `json:"report_dir"`
	CodeVersion   CodeVersion       `json:"code_version"`
	Verification  Verification      `json:"verification"`
	Campaigns     []CampaignSummary `json:"campaigns"`
}
