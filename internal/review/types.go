package review

// Box 描述截图中一个区域的轴对齐包围盒（像素坐标）。
type Box struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// ThresholdOptions 控制区域指纹比较的判定阈值。
type ThresholdOptions struct {
	ColorEuclideanThreshold float64 `json:"ColorEuclideanThreshold"`
	StructureThreshold      float64 `json:"StructureThreshold"`
	GeometryThreshold       float64 `json:"GeometryThreshold"`
	PixelThreshold          int     `json:"PixelThreshold"`
}

// DefaultOptions 返回与演练数据一致的默认阈值。
func DefaultOptions() ThresholdOptions {
	return ThresholdOptions{
		ColorEuclideanThreshold: 22,
		StructureThreshold:      0.05,
		GeometryThreshold:       0.02,
		PixelThreshold:          16,
	}
}

// Geometry 描述新旧包围盒之间的几何位移与归一化幅度。
type Geometry struct {
	DX    int     `json:"dx"`
	DY    int     `json:"dy"`
	DW    int     `json:"dw"`
	DH    int     `json:"dh"`
	Norm  float64 `json:"norm"`
	Moved bool    `json:"moved"`
}

// RegionReport 是单个区域新旧指纹比较的结论。
type RegionReport struct {
	RegionID              string   `json:"regionId"`
	Name                  string   `json:"name"`
	PresentOld            bool     `json:"presentOld"`
	PresentNew            bool     `json:"presentNew"`
	BoxOld                Box      `json:"boxOld"`
	BoxNew                Box      `json:"boxNew"`
	Kind                  string   `json:"kind"`
	Changed               bool     `json:"changed"`
	ColorDistance         float64  `json:"colorDistance"`
	ColorNorm             float64  `json:"colorNorm"`
	StructureGridDistance float64  `json:"structureGridDistance"`
	StructureDistance     float64  `json:"structureDistance"`
	Geometry              Geometry `json:"geometry"`
	PixelDiffRatio        float64  `json:"pixelDiffRatio"`
	FingerprintOld        any      `json:"fingerprintOld,omitempty"`
	FingerprintNew        any      `json:"fingerprintNew,omitempty"`
}

// ScanSummary 汇总整页的变化计数。
type ScanSummary struct {
	RegionsTotal     int `json:"regionsTotal"`
	RegionsChanged   int `json:"regionsChanged"`
	ColorChanges     int `json:"colorChanges"`
	StructureChanges int `json:"structureChanges"`
	BothChanges      int `json:"bothChanges"`
	MissingRegions   int `json:"missingRegions"`
	AddedRegions     int `json:"addedRegions"`
}

// ScanReport 是按区域指纹比较两版截图后产出的完整报告。
type ScanReport struct {
	PageID            string           `json:"pageId"`
	BaselineVersion   string           `json:"baselineVersion"`
	UpdatedVersion    string           `json:"updatedVersion"`
	BaselineLabel     string           `json:"baselineLabel"`
	UpdatedLabel      string           `json:"updatedLabel"`
	GeneratedAt       string           `json:"generatedAt"`
	OverallSimilarity float64          `json:"overallSimilarity"`
	OverallDiffRatio  float64          `json:"overallDiffRatio"`
	Note              string           `json:"note"`
	Options           ThresholdOptions `json:"options"`
	Regions           []RegionReport   `json:"regions"`
	Summary           ScanSummary      `json:"summary"`
}

// 提示状态机取值。
const (
	StatusActive  = "active"  // 说明与当前截图一致
	StatusStale   = "stale"   // 指纹检测到变化，待人工处理
	StatusIgnored = "ignored" // 人工确认忽略，旧说明留档
	StatusUpdated = "updated" // 说明已按新截图更新
	StatusExpired = "expired" // 更新失败，保留旧提示并标记过期
)

// HistoryEntry 记录提示生命周期中的一次状态变迁。
type HistoryEntry struct {
	At         string `json:"at"`
	Action     string `json:"action"`
	Detail     string `json:"detail"`
	ChangeKind string `json:"changeKind,omitempty"`
	Actor      string `json:"actor,omitempty"`
}

// HintState 是一条视觉说明（提示）的完整状态。
type HintState struct {
	ID                string         `json:"id"`
	PageID            string         `json:"pageId"`
	RegionID          string         `json:"regionId"`
	RegionName        string         `json:"regionName"`
	Title             string         `json:"title"`
	Description       string         `json:"description"`
	ExpectedColor     string         `json:"expectedColor"`
	ExpectedStructure string         `json:"expectedStructure"`
	Status            string         `json:"status"`
	VersionBound      string         `json:"versionBound"`
	CreatedAt         string         `json:"createdAt"`
	UpdatedAt         string         `json:"updatedAt"`
	History           []HistoryEntry `json:"history"`
}

// 人工决策类型与结果取值。
const (
	DecisionIgnore = "ignore"
	DecisionUpdate = "update"

	OutcomeIgnored             = "ignored"
	OutcomeUpdated             = "updated"
	OutcomeUpdateFailedKeptOld = "update_failed_kept_old"
)

// Decision 是一次人工复核动作的留档记录。
type Decision struct {
	ID                     string `json:"id"`
	Seq                    int    `json:"seq"`
	Type                   string `json:"type"`
	HintID                 string `json:"hintId"`
	HintTitle              string `json:"hintTitle"`
	RegionID               string `json:"regionId"`
	Actor                  string `json:"actor"`
	Reason                 string `json:"reason,omitempty"`
	OldDescription         string `json:"oldDescription"`
	OldDescriptionVerified bool   `json:"oldDescriptionVerified"`
	NewDescription         string `json:"newDescription,omitempty"`
	Outcome                string `json:"outcome"`
	StatusAfter            string `json:"statusAfter"`
	Error                  string `json:"error,omitempty"`
	CreatedAt              string `json:"createdAt"`
}

// ReviewFile 是投递到 JSON 文件的复核结果容器。
type ReviewFile struct {
	Schema          string      `json:"schema"`
	Task            string      `json:"task"`
	PageID          string      `json:"pageId"`
	BaselineVersion string      `json:"baselineVersion"`
	UpdatedVersion  string      `json:"updatedVersion"`
	GeneratedAt     string      `json:"generatedAt"`
	UpdatedAt       string      `json:"updatedAt"`
	DecisionCount   int         `json:"decisionCount"`
	Decisions       []Decision  `json:"decisions"`
	HintStates      []HintState `json:"hintStates"`
}

// ChangeView 是并排展示接口中单个区域的前后对照项。
type ChangeView struct {
	RegionID          string   `json:"regionId"`
	Name              string   `json:"name"`
	Kind              string   `json:"kind"`
	Changed           bool     `json:"changed"`
	BoxOld            Box      `json:"boxOld"`
	BoxNew            Box      `json:"boxNew"`
	Geometry          Geometry `json:"geometry"`
	ColorNorm         float64  `json:"colorNorm"`
	StructureDistance float64  `json:"structureDistance"`
	PixelDiffRatio    float64  `json:"pixelDiffRatio"`
	HintID            string   `json:"hintId"`
	HintTitle         string   `json:"hintTitle"`
	HintStatus        string   `json:"hintStatus"`
	OldDescription    string   `json:"oldDescription"`
	NewDescription    string   `json:"newDescription,omitempty"`
}
