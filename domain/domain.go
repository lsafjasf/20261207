// Package domain 定义变异测试分诊系统的核心领域类型。
//
// 系统关注的事实链是：变更代码产生变异体 -> 对每个变异体跑测试版本 ->
// 记录每个测试的真实结果（通过/失败/超时分开）-> 判定变异体是否被杀死 ->
// 未杀死的变异体进入可复核的分诊记录 -> 校验后归档到 JSON。
package domain

import "time"

// TestStatus 是单个测试用例的真实执行结果。
// 超时与真正通过严格分开，绝不允许把超时算作通过。
type TestStatus string

const (
	StatusPass    TestStatus = "pass"
	StatusFail    TestStatus = "fail"
	StatusTimeout TestStatus = "timeout"
)

// Valid 报告状态是否为受支持的取值。
func (s TestStatus) Valid() bool {
	switch s {
	case StatusPass, StatusFail, StatusTimeout:
		return true
	default:
		return false
	}
}

// MutantStatus 是变异体相对于测试套件的判定。
type MutantStatus string

const (
	// MutantSurvived 表示没有任何测试因变异而失败，变异未被杀死。
	MutantSurvived MutantStatus = "survived"
	// MutantKilled 表示至少一个测试因变异而失败。
	MutantKilled MutantStatus = "killed"
	// MutantTimeoutOnly 表示只有测试超时、没有真实失败，
	// 不能据此判定变异被杀死。
	MutantTimeoutOnly MutantStatus = "timeout_only"
	// MutantNotRun 表示尚未对该变异体执行测试。
	MutantNotRun MutantStatus = "not_run"
)

// TriageState 是未杀死变异体的处理状态。
type TriageState string

const (
	TriageOpen     TriageState = "open"
	TriageIgnored  TriageState = "ignored"
	TriageFixed    TriageState = "fixed"
	TriageAccepted TriageState = "accepted"
)

// FileVersion 描述某个源文件在某次变更中的具体版本。
// 未覆盖路径与变异体都按文件版本隔离，历史快照不会被新版本覆盖。
type FileVersion struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// LineRange 是文件内的一段连续行，两端均包含。
type LineRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// Change 是一次代码变更，按文件版本登记受影响的行区间。
type Change struct {
	ID        string      `json:"id"`
	File      FileVersion `json:"file"`
	ChangedAt time.Time   `json:"changedAt"`
	Lines     []LineRange `json:"lines"`
	Summary   string      `json:"summary"`
}

// Mutant 是针对某文件版本某行区间生成的变异体。
type Mutant struct {
	ID       string      `json:"id"`
	ChangeID string      `json:"changeId"`
	File     FileVersion `json:"file"`
	Line     int         `json:"line"`
	Kind     string      `json:"kind"`
	Original string      `json:"original"`
	Mutated  string      `json:"mutated"`
}

// TestCase 是测试套件中的一个用例及其所属测试版本。
type TestCase struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// TestResult 是单个测试在某次变异执行中的真实结果。
type TestResult struct {
	TestID   string        `json:"testId"`
	Status   TestStatus    `json:"status"`
	Duration time.Duration `json:"duration"`
	Message  string        `json:"message,omitempty"`
}

// Run 是一次变异测试执行编号及其测试版本。
type Run struct {
	Number      int       `json:"number"`
	TestVersion string    `json:"testVersion"`
	StartedAt   time.Time `json:"startedAt"`
	Note        string    `json:"note,omitempty"`
}

// CoverageSnapshot 是某文件版本在某次运行中的覆盖率快照，历史保留。
type CoverageSnapshot struct {
	File         FileVersion `json:"file"`
	RunNumber    int         `json:"runNumber"`
	TestVersion  string      `json:"testVersion"`
	CoveredLines []int       `json:"coveredLines"`
	RecordedAt   time.Time   `json:"recordedAt"`
	CoveragePct  float64     `json:"coveragePct"`
}

// UncoveredPath 是按文件版本单独列出的未覆盖路径。
// 每个条目保留它被发现时的历史快照、处理状态与运行编号。
type UncoveredPath struct {
	ID         string      `json:"id"`
	File       FileVersion `json:"file"`
	Lines      LineRange   `json:"lines"`
	RunNumber  int         `json:"runNumber"`
	Discovered time.Time   `json:"discovered"`
	State      TriageState `json:"state"`
	SnapshotID string      `json:"snapshotId"`
	Reason     string      `json:"reason,omitempty"`
}

// MutationResult 汇总一次变异执行：变异体、运行编号与逐测试结果。
type MutationResult struct {
	MutantID string       `json:"mutantId"`
	Run      Run          `json:"run"`
	Results  []TestResult `json:"results"`
	Verdict  MutantStatus `json:"verdict"`
}

// TriageEvent 记录分诊过程中的状态流转，保证回传记录可复核。
type TriageEvent struct {
	At     time.Time   `json:"at"`
	From   TriageState `json:"from"`
	To     TriageState `json:"to"`
	Actor  string      `json:"actor"`
	Detail string      `json:"detail,omitempty"`
}

// TriageRecord 是一个未杀死变异体的可复核回传记录。
type TriageRecord struct {
	ID           string        `json:"id"`
	Mutant       Mutant        `json:"mutant"`
	LatestRun    Run           `json:"latestRun"`
	State        TriageState   `json:"state"`
	History      []TriageEvent `json:"history"`
	IgnoreReason string        `json:"ignoreReason,omitempty"`
	TestVersion  string        `json:"testVersion,omitempty"`
	Archived     bool          `json:"archived"`
	ArchivedAt   *time.Time    `json:"archivedAt,omitempty"`
	Assertions   []TestResult  `json:"assertions,omitempty"`
	CreatedAt    time.Time     `json:"createdAt"`
	UpdatedAt    time.Time     `json:"updatedAt"`
}

// WeakArea 把一个文件版本的薄弱程度量化，结合变更与变异结果。
type WeakArea struct {
	File            FileVersion `json:"file"`
	ChangeID        string      `json:"changeId"`
	MutantTotal     int         `json:"mutantTotal"`
	Survived        int         `json:"survived"`
	TimeoutOnly     int         `json:"timeoutOnly"`
	Killed          int         `json:"killed"`
	CoveragePct     float64     `json:"coveragePct"`
	UncoveredRanges []LineRange `json:"uncoveredRanges"`
	// WeaknessScore 越高越薄弱：存活率权重最高，覆盖率缺口次之。
	WeaknessScore float64 `json:"weaknessScore"`
}

// WeakAreaReport 是按薄弱程度降序排列的定位结果。
type WeakAreaReport struct {
	GeneratedAt time.Time  `json:"generatedAt"`
	Areas       []WeakArea `json:"areas"`
}
