package rendercheck

import "time"

type Viewport struct {
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	DevicePixelRatio float64 `json:"devicePixelRatio,omitempty"`
}

type Font struct {
	Family     string  `json:"family"`
	Size       float64 `json:"size"`
	Weight     int     `json:"weight,omitempty"`
	LineHeight float64 `json:"lineHeight,omitempty"`
}

type Features map[string]bool

type RenderConfig struct {
	Viewport Viewport `json:"viewport"`
	Font     Font     `json:"font"`
	Features Features `json:"features"`
}

type ConfigPatch struct {
	Viewport *Viewport `json:"viewport,omitempty"`
	Font     *Font     `json:"font,omitempty"`
	Features Features  `json:"features,omitempty"`
}

type Difference struct {
	Field    string `json:"field"`
	Expected any    `json:"expected"`
	Actual   any    `json:"actual"`
}

type Device struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Platform  string       `json:"platform"`
	Online    bool         `json:"online"`
	Config    RenderConfig `json:"config"`
	UpdatedAt time.Time    `json:"updatedAt"`
}

type Component struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	DependsOn []string `json:"dependsOn"`
	Revision  int      `json:"revision"`
}

type Observation struct {
	ComponentID string       `json:"componentId"`
	Patch       *ConfigPatch `json:"patch,omitempty"`
}

type RunStatus string

const (
	RunMerged       RunStatus = "merged"
	RunPendingMerge RunStatus = "pending_merge"
)

type Run struct {
	ID           string        `json:"id"`
	Number       int           `json:"number"`
	DeviceID     string        `json:"deviceId"`
	Caller       string        `json:"caller"`
	Status       RunStatus     `json:"status"`
	Observations []Observation `json:"observations"`
	ResultIDs    []string      `json:"resultIds"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`
}

type ResultStatus string

const (
	ResultMatch        ResultStatus = "match"
	ResultAnomaly      ResultStatus = "anomaly"
	ResultPendingMerge ResultStatus = "pending_merge"
)

type Confirmation struct {
	Caller   string    `json:"caller"`
	Decision string    `json:"decision"`
	Note     string    `json:"note,omitempty"`
	At       time.Time `json:"at"`
}

type Result struct {
	ID          string        `json:"id"`
	RunID       string        `json:"runId"`
	RunNumber   int           `json:"runNumber"`
	ComponentID string        `json:"componentId"`
	DeviceID    string        `json:"deviceId"`
	Caller      string        `json:"caller"`
	Actual      RenderConfig  `json:"actual"`
	Expected    RenderConfig  `json:"expected"`
	Differences []Difference  `json:"differences"`
	Status      ResultStatus  `json:"status"`
	Revision    int           `json:"revision"`
	SnapshotIDs []string      `json:"snapshotIds,omitempty"`
	Confirmed   *Confirmation `json:"confirmed,omitempty"`
	UpdatedAt   time.Time     `json:"updatedAt"`
}

type SnapshotSource struct {
	Kind       string `json:"kind"`
	DeviceID   string `json:"deviceId"`
	DeviceName string `json:"deviceName"`
	Platform   string `json:"platform"`
	Caller     string `json:"caller"`
	RunID      string `json:"runId"`
	RunNumber  int    `json:"runNumber"`
	CapturedAt string `json:"capturedAt"`
	MockPage   string `json:"mockPage"`
}

type IssueScreenshot struct {
	URL         string `json:"url"`
	ContentType string `json:"contentType"`
	Alt         string `json:"alt"`
}

type RenderEvidence struct {
	ExpectedHash string `json:"expectedHash"`
	ActualHash   string `json:"actualHash"`
}

type Snapshot struct {
	SchemaVersion   int             `json:"schemaVersion"`
	Kind            string          `json:"kind"`
	ID              string          `json:"id"`
	RunID           string          `json:"runId"`
	RunNumber       int             `json:"runNumber"`
	ComponentID     string          `json:"componentId"`
	ComponentName   string          `json:"componentName"`
	DeviceID        string          `json:"deviceId"`
	DeviceConfig    RenderConfig    `json:"deviceConfig"`
	ActualConfig    RenderConfig    `json:"actualConfig"`
	ExpectedConfig  RenderConfig    `json:"expectedConfig"`
	Differences     []Difference    `json:"differences"`
	Source          SnapshotSource  `json:"source"`
	IssueScreenshot IssueScreenshot `json:"issueScreenshot"`
	Render          RenderEvidence  `json:"render"`
	Revision        int             `json:"revision"`
	CreatedAt       time.Time       `json:"createdAt"`
}

type Recalculation struct {
	ID              string    `json:"id"`
	Field           string    `json:"field"`
	Caller          string    `json:"caller"`
	Affected        []string  `json:"affectedComponents"`
	Recalculated    []string  `json:"recalculatedResults"`
	PreservedManual []string  `json:"preservedManualResults,omitempty"`
	CreatedAt       time.Time `json:"createdAt"`
}

type State struct {
	SchemaVersion  int             `json:"schemaVersion"`
	Expected       RenderConfig    `json:"expected"`
	Devices        []Device        `json:"devices"`
	Components     []Component     `json:"components"`
	Runs           []Run           `json:"runs"`
	Results        []Result        `json:"results"`
	Recalculations []Recalculation `json:"recalculations"`
	NextRunNumber  int             `json:"nextRunNumber"`
}
