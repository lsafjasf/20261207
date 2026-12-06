// Package domain 定义会议重连后说话人锚点系统的核心领域类型。
package domain

import "time"

// CandidateSource 表示候选说话人的证据来源。
type CandidateSource string

const (
	SourceVoiceprint CandidateSource = "voiceprint" // 声纹相似度
	SourceOverlap    CandidateSource = "overlap"    // 时间重叠/邻接推断
	SourceManual     CandidateSource = "manual"     // 人工归属
)

// CandidateStatus 表示候选的处理状态：mock 只产出候选，不替用户决定。
type CandidateStatus string

const (
	CandPending  CandidateStatus = "pending"
	CandAccepted CandidateStatus = "accepted"
	CandRejected CandidateStatus = "rejected"
	CandExpired  CandidateStatus = "expired"
)

// AnchorStatus 表示每句锚点的归属状态。
type AnchorStatus string

const (
	AnchorUnassigned AnchorStatus = "unassigned" // 低置信或无候选，保持未归属
	AnchorAssigned   AnchorStatus = "assigned"
)

// LeaseStatus 表示资源租约状态。
type LeaseStatus string

const (
	LeaseActive   LeaseStatus = "active"
	LeaseReleased LeaseStatus = "released"
	LeaseExpired  LeaseStatus = "expired"
)

// Speaker 是会议中的已知说话人。
type Speaker struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Segment 是一次 ASR 转写片段（重连后会以相同 ID 再次出现）。
type Segment struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
}

// Utterance 是每一句转写及其锚点。锚点在重连覆盖时保持稳定。
type Utterance struct {
	ID         string      `json:"id"`
	Text       string      `json:"text"`
	StartMs    int64       `json:"startMs"`
	EndMs      int64       `json:"endMs"`
	Anchor     Anchor      `json:"anchor"`
	Candidates []Candidate `json:"candidates"`
	CreatedAt  time.Time   `json:"createdAt"`
	UpdatedAt  time.Time   `json:"updatedAt"`
}

// Anchor 把一句话固定到某个说话人；未归属时 SpeakerID 为空。
type Anchor struct {
	SpeakerID  string          `json:"speakerId,omitempty"`
	Status     AnchorStatus    `json:"status"`
	Confidence float64         `json:"confidence"`
	Source     CandidateSource `json:"source,omitempty"`
	UpdatedAt  time.Time       `json:"updatedAt"`
}

// Candidate 是单个说话人候选及其证据与处理状态。
type Candidate struct {
	ID          string          `json:"id"`
	UtteranceID string          `json:"utteranceId"`
	SpeakerID   string          `json:"speakerId"`
	Source      CandidateSource `json:"source"`
	Score       float64         `json:"score"`      // 0~1，声纹相似度或重叠权重
	Confidence  float64         `json:"confidence"` // 归一化后的置信度 0~1
	Evidence    string          `json:"evidence"`
	Status      CandidateStatus `json:"status"`
	CreatedAt   time.Time       `json:"createdAt"`
	DecidedAt   *time.Time      `json:"decidedAt,omitempty"`
}

// LowConfidenceThreshold 低于该置信度的候选不会被自动归属。
const LowConfidenceThreshold = 0.6

// Revision 记录一次锚点改派，保留旧值。
type Revision struct {
	ID            string          `json:"id"`
	UtteranceID   string          `json:"utteranceId"`
	FromSpeakerID string          `json:"fromSpeakerId,omitempty"`
	ToSpeakerID   string          `json:"toSpeakerId,omitempty"`
	FromStatus    AnchorStatus    `json:"fromStatus"`
	ToStatus      AnchorStatus    `json:"toStatus"`
	Source        CandidateSource `json:"source"`
	Reason        string          `json:"reason"`
	Actor         string          `json:"actor"`
	CheckpointID  string          `json:"checkpointId,omitempty"`
	LeaseID       string          `json:"leaseId,omitempty"`
	CreatedAt     time.Time       `json:"createdAt"`
}

// Lease 是逐句改派前获取的资源租约。
type Lease struct {
	ID         string        `json:"id"`
	ResourceID string        `json:"resourceId"` // 通常为 utterance:<id>
	Holder     string        `json:"holder"`
	TTL        time.Duration `json:"ttl"`
	AcquiredAt time.Time     `json:"acquiredAt"`
	ExpiresAt  time.Time     `json:"expiresAt"`
	ReleasedAt *time.Time    `json:"releasedAt,omitempty"`
	Status     LeaseStatus   `json:"status"`
}

// Checkpoint 是改派前的控制入口，支持逐句回滚到该快照。
type Checkpoint struct {
	ID        string            `json:"id"`
	Reason    string            `json:"reason"`
	CreatedAt time.Time         `json:"createdAt"`
	Anchors   map[string]Anchor `json:"anchors"` // utteranceID -> 锚点快照
	Restored  bool              `json:"restored"`
}

// CandidateBatch 记录一次 mock 候选生成，保留来源与处理状态。
type CandidateBatch struct {
	ID            string            `json:"id"`
	UtteranceID   string            `json:"utteranceId"`
	Sources       []CandidateSource `json:"sources"`
	GeneratedAt   time.Time         `json:"generatedAt"`
	LeaseID       string            `json:"leaseId,omitempty"`
	LowConfidence bool              `json:"lowConfidence"`
}

// State 是服务内存状态的可持久化快照。
type State struct {
	Speakers    []Speaker        `json:"speakers"`
	Utterances  []Utterance      `json:"utterances"`
	Checkpoints []Checkpoint     `json:"checkpoints"`
	Batches     []CandidateBatch `json:"batches"`
	Leases      []Lease          `json:"leases"`
	SavedAt     time.Time        `json:"savedAt"`
}
