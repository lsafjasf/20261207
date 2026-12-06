package domain

import "time"

// Slide 是演示稿单页，记录内容所依据的材料版本，支持逐页调整。
type Slide struct {
	ID             string      `json:"id"`
	Ordinal        int         `json:"ordinal"`
	Title          string      `json:"title"`
	SpeakerNotes   string      `json:"speaker_notes"`
	ClaimIDs       []string    `json:"claim_ids"`
	BoundVersion   string      `json:"bound_version"`
	ContentVersion int         `json:"content_version"`
	Status         SlideStatus `json:"status"`
	UpdatedAt      time.Time   `json:"updated_at,omitzero"`
}

// Deck 聚合幻灯片，并记录工作流当前阶段。
type Deck struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	SlideIDs  []string  `json:"slide_ids"`
	Stage     Stage     `json:"stage"`
	UpdatedAt time.Time `json:"updated_at,omitzero"`
}

// Candidate 是本地 mock 返回的标题或讲稿候选，保留来源与处理状态。
type Candidate struct {
	ID        string          `json:"id"`
	SlideID   string          `json:"slide_id"`
	Kind      string          `json:"kind"`
	Text      string          `json:"text"`
	Source    string          `json:"source"`
	Status    CandidateStatus `json:"status"`
	Caller    string          `json:"caller"`
	CreatedAt time.Time       `json:"created_at,omitzero"`
	HandledAt time.Time       `json:"handled_at,omitzero"`
}

// Rewrite 是人工改写记录，可关联被改写的 mock 候选。
type Rewrite struct {
	ID          string    `json:"id"`
	SlideID     string    `json:"slide_id"`
	Field       string    `json:"field"`
	FromText    string    `json:"from_text"`
	ToText      string    `json:"to_text"`
	CandidateID string    `json:"candidate_id,omitempty"`
	Caller      string    `json:"caller"`
	CreatedAt   time.Time `json:"created_at,omitzero"`
}

// DeliveryRecord 记录每次 JSON 文件投递的元数据与调用方。
type DeliveryRecord struct {
	ID          string    `json:"id"`
	Kind        string    `json:"kind"`
	Path        string    `json:"path"`
	Caller      string    `json:"caller"`
	Role        Role      `json:"role"`
	RecordCount int       `json:"record_count"`
	CreatedAt   time.Time `json:"created_at,omitzero"`
}

// AuditEntry 是写操作的审计日志。
type AuditEntry struct {
	ID        string    `json:"id"`
	Action    string    `json:"action"`
	Caller    string    `json:"caller"`
	Role      Role      `json:"role"`
	Target    string    `json:"target,omitempty"`
	Detail    string    `json:"detail,omitempty"`
	CreatedAt time.Time `json:"created_at,omitzero"`
}

// State 是服务的完整持久化状态，序列化为单个 JSON 文件。
type State struct {
	Seq        int                         `json:"seq"`
	Documents  map[string]*Document        `json:"documents"`
	Versions   map[string]*DocumentVersion `json:"versions"`
	Paragraphs map[string]*Paragraph       `json:"paragraphs"`
	Evidence   map[string]*Evidence        `json:"evidence"`
	Claims     map[string]*Claim           `json:"claims"`
	Slides     map[string]*Slide           `json:"slides"`
	Decks      map[string]*Deck            `json:"decks"`
	Candidates map[string]*Candidate       `json:"candidates"`
	Rewrites   map[string]*Rewrite         `json:"rewrites"`
	Deliveries []*DeliveryRecord           `json:"deliveries"`
	Audit      []*AuditEntry               `json:"audit"`
}

// NewState 返回初始化后的空状态。
func NewState() *State {
	return &State{
		Documents:  map[string]*Document{},
		Versions:   map[string]*DocumentVersion{},
		Paragraphs: map[string]*Paragraph{},
		Evidence:   map[string]*Evidence{},
		Claims:     map[string]*Claim{},
		Slides:     map[string]*Slide{},
		Decks:      map[string]*Deck{},
		Candidates: map[string]*Candidate{},
		Rewrites:   map[string]*Rewrite{},
	}
}
