package domain

import "time"

// CommitStatus is the lifecycle state of a commit node in the review graph.
type CommitStatus string

const (
	StatusActive      CommitStatus = "active"     // part of the current graph
	StatusWithdrawn   CommitStatus = "withdrawn"  // author pulled the commit back
	StatusInvalidated CommitStatus = "invalid"    // predecessor withdrawal invalidated it
	StatusRebased     CommitStatus = "rebased"    // replaced by a new node after rebase
	StatusMerged      CommitStatus = "merged"     // merged into the target branch
	StatusRolledBack  CommitStatus = "rolledback" // merge failed, only this commit undone
)

// CommitNode is a vertex of the maintained commit graph. Nodes are identified
// by a stable running number; the git SHA may change after a rebase while the
// PatchID stays the same, which is how rebased nodes are re-recognized.
type CommitNode struct {
	ID            int          `json:"id"`
	SHA           string       `json:"sha"`
	PatchID       string       `json:"patch_id"`
	Title         string       `json:"title"`
	ParentIDs     []int        `json:"parent_ids"`
	Files         []string     `json:"files"`
	PatchOrder    int          `json:"patch_order"`
	Interface     string       `json:"interface"`
	Version       string       `json:"version"`
	Status        CommitStatus `json:"status"`
	ReplacedBy    int          `json:"replaced_by,omitempty"`
	InvalidatedBy int          `json:"invalidated_by,omitempty"`
	CreatedAt     time.Time    `json:"created_at"`
	UpdatedAt     time.Time    `json:"updated_at"`
}

// ReviewStatus describes whether a review unit can be merged on its own.
type ReviewStatus string

const (
	ReviewOpen      ReviewStatus = "open"
	ReviewBlocked   ReviewStatus = "blocked" // depends on invalid/withdrawn work
	ReviewInvalid   ReviewStatus = "invalid" // invalidated by predecessor withdrawal
	ReviewMergeable ReviewStatus = "mergeable"
	ReviewMerged    ReviewStatus = "merged"
)

// Review groups commits that must be evaluated together. Reviews are split by
// service interface version: independently mergeable units never share a review.
type Review struct {
	ID          string       `json:"id"`
	Interface   string       `json:"interface"`
	Version     string       `json:"version"`
	CommitIDs   []int        `json:"commit_ids"`
	Status      ReviewStatus `json:"status"`
	Independent bool         `json:"independent"`
	Reason      string       `json:"reason,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

// BatchStatus tracks the processing state of a merge batch.
type BatchStatus string

const (
	BatchPrepared  BatchStatus = "prepared"
	BatchRunning   BatchStatus = "running"
	BatchFailed    BatchStatus = "failed"
	BatchCompleted BatchStatus = "completed"
)

// Batch is a versioned collection of reviews processed together.
type Batch struct {
	Number       int         `json:"number"`
	Interface    string      `json:"interface"`
	Version      string      `json:"version"`
	ReviewIDs    []string    `json:"review_ids"`
	CommitOrder  []int       `json:"commit_order"`
	Status       BatchStatus `json:"status"`
	Applied      []int       `json:"applied"`
	FailedCommit int         `json:"failed_commit,omitempty"`
	Failure      string      `json:"failure,omitempty"`
	CreatedAt    time.Time   `json:"created_at"`
	UpdatedAt    time.Time   `json:"updated_at"`
}

// RollbackPoint archives the exact state a single commit was reverted to. The
// running number, processing state and status are preserved on rollback.
type RollbackPoint struct {
	ID        string       `json:"id"`
	BatchNo   int          `json:"batch_no"`
	CommitID  int          `json:"commit_id"`
	SHA       string       `json:"sha"`
	PatchID   string       `json:"patch_id"`
	Status    CommitStatus `json:"status_before"`
	Snapshot  *CommitNode  `json:"snapshot"`
	Source    string       `json:"source"`
	CreatedAt time.Time    `json:"created_at"`
}

// AdjustmentKind enumerates the manual operations an operator can perform.
type AdjustmentKind string

const (
	AdjustWithdraw AdjustmentKind = "withdraw"
	AdjustRebase   AdjustmentKind = "rebase"
	AdjustPriority AdjustmentKind = "priority"
	AdjustRequeue  AdjustmentKind = "requeue"
)

// ManualAdjustment is an archived audit record of an operator action plus the
// source it originated from.
type ManualAdjustment struct {
	ID        string         `json:"id"`
	Kind      AdjustmentKind `json:"kind"`
	CommitID  int            `json:"commit_id"`
	Payload   map[string]any `json:"payload,omitempty"`
	Source    string         `json:"source"`
	CreatedAt time.Time      `json:"created_at"`
}
