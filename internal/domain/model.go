package domain

import "time"

// Role 是调用方在系统中的角色，权限按角色级别判定。
type Role string

const (
	RoleViewer   Role = "viewer"
	RoleEditor   Role = "editor"
	RoleReviewer Role = "reviewer"
	RoleAdmin    Role = "admin"
)

// Level 返回角色权限级别，数值越大权限越高。
func (r Role) Level() int {
	switch r {
	case RoleViewer:
		return 1
	case RoleEditor:
		return 2
	case RoleReviewer:
		return 3
	case RoleAdmin:
		return 4
	default:
		return 0
	}
}

func (r Role) Valid() bool { return r.Level() > 0 }

// Stage 是工作流阶段，操作按阶段逐步开放。
type Stage string

const (
	StageIngest   Stage = "ingest"
	StageEvidence Stage = "evidence"
	StageDraft    Stage = "draft"
	StageReview   Stage = "review"
	StagePublish  Stage = "publish"
)

// Order 返回阶段序号，未识别阶段返回 -1。
func (s Stage) Order() int {
	switch s {
	case StageIngest:
		return 0
	case StageEvidence:
		return 1
	case StageDraft:
		return 2
	case StageReview:
		return 3
	case StagePublish:
		return 4
	default:
		return -1
	}
}

func (s Stage) Valid() bool { return s.Order() >= 0 }

// ClaimStatus 描述主张是否仍有有效证据支撑。
type ClaimStatus string

const (
	ClaimSupported   ClaimStatus = "supported"
	ClaimUnsupported ClaimStatus = "unsupported"
)

// SlideStatus 描述单页幻灯片的生命周期状态。
type SlideStatus string

const (
	SlideDraft     SlideStatus = "draft"
	SlideConfirmed SlideStatus = "confirmed"
	SlideReopened  SlideStatus = "reopened"
)

// CandidateStatus 描述本地 mock 候选的人工处理状态。
type CandidateStatus string

const (
	CandidateProposed CandidateStatus = "proposed"
	CandidateAccepted CandidateStatus = "accepted"
	CandidateRejected CandidateStatus = "rejected"
)

// Document 是研究材料，每次更新产生一个不可变新版本。
type Document struct {
	ID             string    `json:"id"`
	Title          string    `json:"title"`
	CurrentVersion int       `json:"current_version"`
	VersionIDs     []string  `json:"version_ids"`
	CreatedAt      time.Time `json:"created_at,omitzero"`
	UpdatedAt      time.Time `json:"updated_at,omitzero"`
}

// DocumentVersion 是材料的某个不可变版本，持有该版本下的段落集合。
type DocumentVersion struct {
	ID           string    `json:"id"`
	DocumentID   string    `json:"document_id"`
	Version      int       `json:"version"`
	SourceHash   string    `json:"source_hash"`
	ParagraphIDs []string  `json:"paragraph_ids"`
	CreatedAt    time.Time `json:"created_at,omitzero"`
}

// Paragraph 是版本内的段落，StableKey 用于跨版本匹配同一段落。
type Paragraph struct {
	ID        string `json:"id"`
	VersionID string `json:"version_id"`
	StableKey string `json:"stable_key"`
	Ordinal   int    `json:"ordinal"`
	Text      string `json:"text"`
}

// Evidence 绑定具体文档版本与段落，删除仅置为失效而不清除历史。
type Evidence struct {
	ID          string    `json:"id"`
	VersionID   string    `json:"version_id"`
	ParagraphID string    `json:"paragraph_id"`
	Quote       string    `json:"quote"`
	Note        string    `json:"note,omitempty"`
	Alive       bool      `json:"alive"`
	CreatedBy   string    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at,omitzero"`
	DeletedBy   string    `json:"deleted_by,omitempty"`
	DeletedAt   time.Time `json:"deleted_at,omitzero"`
}

// Claim 是页面主张，必须绑定证据，并记录绑定时的文档版本。
type Claim struct {
	ID           string      `json:"id"`
	Text         string      `json:"text"`
	EvidenceID   string      `json:"evidence_id"`
	BoundVersion string      `json:"bound_version"`
	Status       ClaimStatus `json:"status"`
	Reason       string      `json:"reason,omitempty"`
	CreatedBy    string      `json:"created_by"`
	CreatedAt    time.Time   `json:"created_at,omitzero"`
	UpdatedAt    time.Time   `json:"updated_at,omitzero"`
}
