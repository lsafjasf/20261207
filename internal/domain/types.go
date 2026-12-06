package domain

import "time"

// 说话人：原话与归属人始终随数据保留。
type Speaker struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// 音频区间，单位毫秒。
type AudioRange struct {
	StartMS int64 `json:"start_ms"`
	EndMS   int64 `json:"end_ms"`
}

// 词级不确定性：低置信 token 保留备选词，不静默丢弃。
type UncertainToken struct {
	Text         string   `json:"text"`
	Confidence   float64  `json:"confidence"`
	Alternatives []string `json:"alternatives,omitempty"`
}

// 转写版本：每次（重新）转写都生成新版本，原话原文保留。
type TranscriptVersion struct {
	Version     int              `json:"version"`
	Text        string           `json:"text"`
	Language    string           `json:"language"`
	Confidence  float64          `json:"confidence"`
	Uncertain   []UncertainToken `json:"uncertain_tokens,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
	Transcriber string           `json:"transcriber"`
	// 本地 mock 给出的声学环境证据。
	Accent     string  `json:"accent,omitempty"`
	NoiseLevel float64 `json:"noise_level,omitempty"`
	SNRDB      float64 `json:"snr_db,omitempty"`
}

// 说话人在某一音频区间内的原话（verbatim）。
type Utterance struct {
	Speaker    Speaker    `json:"speaker"`
	Range      AudioRange `json:"range"`
	Text       string     `json:"text"`
	Confidence float64    `json:"confidence"`
}

type Contact struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Aliases []string `json:"aliases,omitempty"`
	Team    string   `json:"team,omitempty"`
}

// 提取候选项的取值，按类型二选一。
type ItemValue struct {
	DueDate  *DueDateValue  `json:"due_date,omitempty"`
	Assignee *AssigneeValue `json:"assignee,omitempty"`
}

type DueDateValue struct {
	Date       string  `json:"date"`
	RawText    string  `json:"raw_text"`
	Confidence float64 `json:"confidence"`
}

type AssigneeCandidate struct {
	ContactID  string   `json:"contact_id"`
	Name       string   `json:"name"`
	Confidence float64  `json:"confidence"`
	MatchedOn  string   `json:"matched_on"`
	Reasons    []string `json:"reasons,omitempty"`
}

type AssigneeValue struct {
	Candidates []AssigneeCandidate `json:"candidates"`
}

type ItemKind string

const (
	KindTitle    ItemKind = "title"
	KindDeadline ItemKind = "deadline"
	KindAssignee ItemKind = "assignee"
)

type ItemStatus string

const (
	ItemPending   ItemStatus = "pending"
	ItemConfirmed ItemStatus = "confirmed"
	ItemRejected  ItemStatus = "rejected"
)

// 从原话中提取的一个可确认候选项。
type ExtractedItem struct {
	ID           string     `json:"id"`
	Kind         ItemKind   `json:"kind"`
	SourceText   string     `json:"source_text"`
	Speaker      Speaker    `json:"speaker"`
	Range        AudioRange `json:"range"`
	Confidence   float64    `json:"confidence"`
	AutoEligible bool       `json:"auto_eligible"`
	Status       ItemStatus `json:"status"`
	Value        ItemValue  `json:"value"`
	DecidedBy    string     `json:"decided_by,omitempty"`
	DecidedAt    *time.Time `json:"decided_at,omitempty"`
}

// 修改记录：任何人工/自动改动都留痕。
type Revision struct {
	At       time.Time `json:"at"`
	Actor    string    `json:"actor"`
	Field    string    `json:"field"`
	OldValue string    `json:"old_value"`
	NewValue string    `json:"new_value"`
	Reason   string    `json:"reason"`
}

type SubmissionStatus string

const (
	SubmissionOpen      SubmissionStatus = "open"
	SubmissionFinalized SubmissionStatus = "finalized"
)

// 分步提交：允许逐项确认后再定稿。
type Submission struct {
	ID        string           `json:"id"`
	MatterKey string           `json:"matter_key"`
	Status    SubmissionStatus `json:"status"`
	Speaker   Speaker          `json:"speaker"`

	// 同一事项的重复语音合并到这里；去重后投递。
	AudioRanges        []AudioRange        `json:"audio_ranges"`
	TranscriptVersions []TranscriptVersion `json:"transcript_versions"`
	Utterances         []Utterance         `json:"utterances"`

	Items     []*ExtractedItem `json:"items"`
	Revisions []Revision       `json:"revisions"`

	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Task struct {
	ID            string    `json:"id"`
	SubmissionID  string    `json:"submission_id"`
	MatterKey     string    `json:"matter_key"`
	Title         string    `json:"title"`
	DueDate       string    `json:"due_date,omitempty"`
	AssigneeID    string    `json:"assignee_id,omitempty"`
	SourceSpeaker Speaker   `json:"source_speaker"`
	Confidence    float64   `json:"confidence"`
	CreatedAt     time.Time `json:"created_at"`
}

// 低置信联系人导致无法建任务时保留的失败证据。
type FailureEvidence struct {
	Reason     string              `json:"reason"`
	ItemID     string              `json:"item_id"`
	SourceText string              `json:"source_text"`
	Speaker    Speaker             `json:"speaker"`
	Range      AudioRange          `json:"range"`
	Candidates []AssigneeCandidate `json:"candidates"`
	At         time.Time           `json:"at"`
}

type BlockedMatter struct {
	SubmissionID string            `json:"submission_id"`
	MatterKey    string            `json:"matter_key"`
	Evidences    []FailureEvidence `json:"evidences"`
}

// 去重后投递到 JSON 文件的记录。
type OutboxRecord struct {
	RecordID           string              `json:"record_id"`
	Submission         *Submission         `json:"submission"`
	Task               *Task               `json:"task,omitempty"`
	Blocked            *BlockedMatter      `json:"blocked,omitempty"`
	AudioRanges        []AudioRange        `json:"audio_ranges"`
	TranscriptVersions []TranscriptVersion `json:"transcript_versions"`
	Revisions          []Revision          `json:"revisions"`
	EmittedAt          time.Time           `json:"emitted_at"`
}
