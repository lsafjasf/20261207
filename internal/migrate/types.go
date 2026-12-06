// Package migrate 实现多仓库发布版本迁移编排：
// 依赖顺序分批、批次内事务式切换、回滚点归档、mock 构建证据、
// 受影响仓库确认闸门与已发布版本回退重新校验。仅依赖 Go 1.24 标准库。
package migrate

import "time"

// 仓库迁移与批次状态常量。
const (
	StatusBatchSucceeded = "succeeded" // 批次内全部仓库完成迁移
	StatusBatchFailed    = "failed"    // 批次内存在失败/被闸门拦截的仓库
	StatusBatchPaused    = "paused"    // 前驱批次失败，后继批次整体暂停

	StatusRepoMigrated      = "migrated"    // 目标版本已切换并通过构建校验
	StatusRepoRolledBack    = "rolled_back" // 切换后校验失败，已按回滚点恢复旧版本
	StatusRepoRetained      = "retained"    // 切换前闸门未过，保留当前版本
	StatusRepoPaused        = "paused"      // 所在批次因前驱失败未执行
	StatusRollbackSucceeded = "succeeded"   // 显式回退完成
	StatusRollbackHeld      = "held"        // 回退校验/确认未过，保留当前版本
	StatusRollbackRejected  = "rejected"    // 回退目标重新校验失败

	BuildSuccess = "success"
	BuildFailure = "failure"

	CodeBuildMissing           = "build_result_missing"
	CodeBuildFailed            = "build_failed"
	CodeConstraintViolation    = "version_constraint_violation"
	CodeUnconfirmedAffected    = "affected_repo_unconfirmed"
	CodeUnpublishedRelease     = "release_not_published"
	CodeCycle                  = "dependency_cycle"
	CodePredecessorBatchFailed = "predecessor_batch_failed"
	CodeRollbackReverifyFailed = "rollback_reverify_failed"
	CodeRollbackConfirmNeeded  = "rollback_confirmation_required"
	CodeRollbackPointMissing   = "rollback_point_missing"
)

// Constraint 描述某发布版本对依赖仓库的语义化版本约束。
type Constraint struct {
	Repo    string `json:"repo"`
	Require string `json:"require"` // 如 ">= v1.5.0"、"^1.4.0"、"= v3.1.0"
}

// Release 是仓库的一个已发布版本及其依赖约束。
type Release struct {
	Version   string       `json:"version"`
	Published bool         `json:"published"`
	Requires  []Constraint `json:"requires,omitempty"`
}

// Repository 是参与迁移的仓库：当前生效版本与目标迁移版本，以及仓库级依赖。
type Repository struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	CurrentVersion string    `json:"currentVersion"`
	TargetVersion  string    `json:"targetVersion"`
	DependsOn      []string  `json:"dependsOn"`
	Releases       []Release `json:"releases"`
}

// Manifest 是迁移场景清单（从本地 mock 目录读取）。
type Manifest struct {
	RunID         string       `json:"runId"`
	Title         string       `json:"title"`
	Description   string       `json:"description"`
	MockBuilds    string       `json:"mockBuilds"`
	Confirmations string       `json:"confirmations"`
	Repositories  []Repository `json:"repositories"`
}

// TestSummary 是 mock 构建中的测试结果证据。
type TestSummary struct {
	Total      int   `json:"total"`
	Passed     int   `json:"passed"`
	Failed     int   `json:"failed"`
	Skipped    int   `json:"skipped"`
	DurationMS int64 `json:"durationMs"`
}

// BuildResult 是从本地 mock 读取的构建结果（运行证据）。
type BuildResult struct {
	Repo       string       `json:"repo"`
	Version    string       `json:"version"`
	Result     string       `json:"result"`
	BuildID    string       `json:"buildId"`
	Source     string       `json:"source,omitempty"`
	Runner     string       `json:"runner,omitempty"`
	StartedAt  time.Time    `json:"startedAt"`
	FinishedAt time.Time    `json:"finishedAt"`
	DurationMS int64        `json:"durationMs"`
	Artifact   string       `json:"artifact,omitempty"`
	Checksum   string       `json:"checksum,omitempty"`
	Tests      *TestSummary `json:"tests,omitempty"`
	Error      string       `json:"error,omitempty"`
	Evidence   []string     `json:"evidence,omitempty"`
	LogTail    string       `json:"logTail,omitempty"`
}

// BuildFile 是 builds.json 的顶层结构。
type BuildFile struct {
	Source string        `json:"source"`
	Note   string        `json:"note"`
	Builds []BuildResult `json:"builds"`
}

// Confirmation 是受影响下游仓库对某上游版本切换的确认记录。
type Confirmation struct {
	Repo        string     `json:"repo"`        // 受影响（下游）仓库
	ForUpstream string     `json:"forUpstream"` // 被切换的上游仓库
	ForVersion  string     `json:"forVersion"`  // 上游目标版本
	Confirmed   bool       `json:"confirmed"`
	ConfirmedBy string     `json:"confirmedBy,omitempty"`
	ConfirmedAt *time.Time `json:"confirmedAt,omitempty"`
	Note        string     `json:"note,omitempty"`
}

// ConfirmationFile 是 confirmations.json 的顶层结构。
type ConfirmationFile struct {
	Source        string         `json:"source"`
	Note          string         `json:"note"`
	Confirmations []Confirmation `json:"confirmations"`
}

// Blocker 是回执中的阻塞项，带批次/仓库定位与证据引用。
type Blocker struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // error / warning
	Batch    int    `json:"batchIndex,omitempty"`
	Repo     string `json:"repo,omitempty"`
	Subject  string `json:"subject,omitempty"`
	Message  string `json:"message"`
	Evidence string `json:"evidence,omitempty"`
}

// ActionRecord 是单个仓库迁移过程中的一步运行记录。
type ActionRecord struct {
	Seq      int            `json:"seq"`
	Kind     string         `json:"kind"` // snapshot/build-evidence/gate/constraint/apply/verify/rollback/pause
	Status   string         `json:"status"`
	Message  string         `json:"message"`
	At       time.Time      `json:"at"`
	Evidence map[string]any `json:"evidence,omitempty"`
}

// RollbackPoint 是批次内某仓库切换前建立的回滚点。
type RollbackPoint struct {
	ID              string            `json:"id"`
	BatchIndex      int               `json:"batchIndex"`
	Repo            string            `json:"repo"`
	Name            string            `json:"name"`
	FromVersion     string            `json:"fromVersion"` // 切换前生效版本
	ToVersion       string            `json:"toVersion"`   // 尝试切换的目标版本
	CreatedAt       time.Time         `json:"createdAt"`
	Applied         bool              `json:"applied"`  // 是否实际执行了切换
	Restored        bool              `json:"restored"` // 是否已按回滚点恢复
	RestoredAt      *time.Time        `json:"restoredAt,omitempty"`
	RestoreReason   string            `json:"restoreReason,omitempty"`
	RestoreEvidence string            `json:"restoreEvidence,omitempty"`
	StateSnapshot   map[string]string `json:"stateSnapshot"` // 建立点时全量生效版本快照
}

// RepoRecord 是单个仓库在批次回执中的处理记录（含运行证据）。
type RepoRecord struct {
	RepoID          string         `json:"repoId"`
	Name            string         `json:"name"`
	BatchIndex      int            `json:"batchIndex"`
	FromVersion     string         `json:"fromVersion"`
	TargetVersion   string         `json:"targetVersion"`
	FinalVersion    string         `json:"finalVersion"`
	Status          string         `json:"status"`
	RollbackPointID string         `json:"rollbackPointId,omitempty"`
	Build           *BuildResult   `json:"build,omitempty"`
	Actions         []ActionRecord `json:"actions"`
	Blockers        []Blocker      `json:"blockers"`
	StartedAt       time.Time      `json:"startedAt"`
	FinishedAt      time.Time      `json:"finishedAt"`
}

// BatchRecord 是一个批次的执行记录（归档为 batch-N.execution.json）。
type BatchRecord struct {
	RunID      string        `json:"runId"`
	BatchIndex int           `json:"batchIndex"`
	BatchID    string        `json:"batchId"`
	Layer      int           `json:"layer"`
	Status     string        `json:"status"`
	RepoIDs    []string      `json:"repoIds"`
	Records    []*RepoRecord `json:"records"`
	Blockers   []Blocker     `json:"blockers"`
	StartedAt  time.Time     `json:"startedAt"`
	FinishedAt time.Time     `json:"finishedAt"`
}

// RollbackArchive 是按批次归档的回滚点集合（batch-N.rollback.json）。
type RollbackArchive struct {
	RunID      string           `json:"runId"`
	BatchIndex int              `json:"batchIndex"`
	BatchID    string           `json:"batchId"`
	ArchivedAt time.Time        `json:"archivedAt"`
	Points     []*RollbackPoint `json:"points"`
}

// ReceiptSummary 是回执计数摘要。
type ReceiptSummary struct {
	Repositories     int `json:"repositories"`
	Batches          int `json:"batches"`
	Migrated         int `json:"migrated"`
	RolledBack       int `json:"rolledBack"`
	Retained         int `json:"retained"`
	Paused           int `json:"paused"`
	BatchesSucceeded int `json:"batchesSucceeded"`
	BatchesFailed    int `json:"batchesFailed"`
	BatchesPaused    int `json:"batchesPaused"`
	Blockers         int `json:"blockers"`
}

// Receipt 是一次迁移运行的处理回执：展示批次与阻塞项，并携带运行证据。
type Receipt struct {
	ID         string         `json:"id"`
	RunID      string         `json:"runId"`
	Title      string         `json:"title"`
	Status     string         `json:"status"` // succeeded / partial / failed
	StartedAt  time.Time      `json:"startedAt"`
	FinishedAt time.Time      `json:"finishedAt"`
	Summary    ReceiptSummary `json:"summary"`
	Batches    []*BatchRecord `json:"batches"`
	Blockers   []Blocker      `json:"blockers"`
	ArchiveDir string         `json:"archiveDir,omitempty"`
}

// RollbackRequest 是已发布版本回退请求。
type RollbackRequest struct {
	Repo      string `json:"repo"`
	ToVersion string `json:"toVersion"`
	Operator  string `json:"operator,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// RollbackRecord 是一次显式回退的归档记录（含重新校验证据与确认闸门结果）。
type RollbackRecord struct {
	ID                 string              `json:"id"`
	RunID              string              `json:"runId,omitempty"`
	Request            RollbackRequest     `json:"request"`
	Status             string              `json:"status"` // succeeded / held / rejected
	FromVersion        string              `json:"fromVersion"`
	ToVersion          string              `json:"toVersion"`
	Operator           string              `json:"operator"`
	Reason             string              `json:"reason"`
	ReverifyBuild      *BuildResult        `json:"reverifyBuild,omitempty"`
	ConstraintChecks   []ConstraintCheck   `json:"constraintChecks"`
	ConfirmationChecks []ConfirmationCheck `json:"confirmationChecks"`
	Blockers           []Blocker           `json:"blockers"`
	Actions            []ActionRecord      `json:"actions"`
	StartedAt          time.Time           `json:"startedAt"`
	FinishedAt         time.Time           `json:"finishedAt"`
	ArchivePath        string              `json:"archivePath,omitempty"`
}

// ConstraintCheck 是一次版本约束求值的结果。
type ConstraintCheck struct {
	Owner     string `json:"owner"` // 约束所属仓库及其版本
	Version   string `json:"version"`
	Repo      string `json:"repo"` // 被约束的依赖仓库
	Require   string `json:"require"`
	Actual    string `json:"actual"` // 求值时该依赖的实际版本
	Satisfied bool   `json:"satisfied"`
}

// ConfirmationCheck 是确认闸门对单个受影响仓库的求值结果。
type ConfirmationCheck struct {
	AffectedRepo string `json:"affectedRepo"`
	ForUpstream  string `json:"forUpstream"`
	ForVersion   string `json:"forVersion"`
	Confirmed    bool   `json:"confirmed"`
	ConfirmedBy  string `json:"confirmedBy,omitempty"`
	Note         string `json:"note,omitempty"`
}

// State 是编排器维护的生效版本状态（原子写入 JSON）。
type State struct {
	RunID     string            `json:"runId"`
	UpdatedAt time.Time         `json:"updatedAt"`
	Versions  map[string]string `json:"versions"`
}
