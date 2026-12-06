package ownership

import "time"

// Contribution 是一条多人贡献记录（从本地 mock 读取）。
type Contribution struct {
	Path         string    `json:"path"`
	User         string    `json:"user"`
	Commits      float64   `json:"commits"`
	LastCommitAt time.Time `json:"lastCommitAt"`
}

// RoleAssignment 是按版本生效的角色记录。version 越大越新。
type RoleAssignment struct {
	User          string    `json:"user"`
	Role          string    `json:"role"`
	EffectiveFrom time.Time `json:"effectiveFrom"`
	Version       int       `json:"version"`
}

// Verification 是所有权校验记录，用于计算保留置信度。
type Verification struct {
	User       string    `json:"user"`
	VerifiedAt time.Time `json:"verifiedAt"`
	Snapshots  int       `json:"snapshots"`
}

// Candidate 是某个目录的一个候选人及其打分明细。
type Candidate struct {
	User            string   `json:"user"`
	Score           float64  `json:"score"`
	CommitScore     float64  `json:"commitScore"`
	DirectoryScore  float64  `json:"directoryScore"`
	RoleScore       float64  `json:"roleScore"`
	Demoted         bool     `json:"demoted"`
	RoleVersion     int      `json:"roleVersion"`
	Retention       *float64 `json:"retentionConfidence,omitempty"`
	HasVerification bool     `json:"hasVerification"`
}

// Override 是按版本落到 JSON 的人工覆盖。
type Override struct {
	Path       string     `json:"path"`
	User       string     `json:"user"`
	Version    int        `json:"version"`
	RoleVer    int        `json:"roleVersion"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	CreatedAt  time.Time  `json:"createdAt"`
	Reviewer   string     `json:"reviewer"`
	Reason     string     `json:"reason"`
	Status     string     `json:"status"`
	ReviewedAt *time.Time `json:"reviewedAt,omitempty"`
	ReviewNote string     `json:"reviewNote,omitempty"`
}

// DiffEntry 描述重算前后单个候选人的变化。
type DiffEntry struct {
	User        string  `json:"user"`
	BeforeScore float64 `json:"beforeScore"`
	AfterScore  float64 `json:"afterScore"`
	Delta       float64 `json:"delta"`
	BeforeRank  int     `json:"beforeRank"`
	AfterRank   int     `json:"afterRank"`
	RankDelta   int     `json:"rankDelta"`
}

// Snapshot 是覆盖到期重算后保存的历史快照与差异范围。
type Snapshot struct {
	ID           string      `json:"id"`
	Path         string      `json:"path"`
	ExpiredUser  string      `json:"expiredUser"`
	Version      int         `json:"version"`
	CreatedAt    time.Time   `json:"createdAt"`
	Before       []Candidate `json:"before"`
	After        []Candidate `json:"after"`
	Diffs        []DiffEntry `json:"diffs"`
	MaxDelta     float64     `json:"maxDelta"`
	OwnerChanged bool        `json:"ownerChanged"`
	NeedsReview  bool        `json:"needsReview"`
	Threshold    float64     `json:"threshold"`
}
