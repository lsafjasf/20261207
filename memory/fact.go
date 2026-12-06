package memory

import "time"

// Fact 是长期记忆中的一条事实。事实可能只在某个时间段成立：
// ValidFrom 为生效期起点，ValidTo 为失效期终点（nil 表示无限期）。
// 新事实通过 Supersedes/SupersededBy 维护替代关系，旧值始终保留。
type Fact struct {
	ID           string     `json:"id"`
	Key          string     `json:"key"`
	Value        string     `json:"value"`
	Version      int        `json:"version"`
	ValidFrom    time.Time  `json:"valid_from"`
	ValidTo      *time.Time `json:"valid_to,omitempty"`
	Supersedes   string     `json:"supersedes,omitempty"`
	SupersededBy string     `json:"superseded_by,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}

// ValidAt 判断事实在时刻 t 是否处于生效期内。
func (f *Fact) ValidAt(t time.Time) bool {
	if t.Before(f.ValidFrom) {
		return false
	}
	if f.ValidTo != nil && !t.Before(*f.ValidTo) {
		return false
	}
	return true
}

// FactSnapshot 是回答生成时刻对事实的快照，旧值随回答永久保留。
type FactSnapshot struct {
	FactID  string `json:"fact_id"`
	Key     string `json:"key"`
	Value   string `json:"value"`
	Version int    `json:"version"`
}

// Answer 是一次回答及其使用记录（上下文快照）。
// 新事实到达只把 Expired 标记置位，Context 快照保持当时旧值不变。
type Answer struct {
	ID        string         `json:"id"`
	Question  string         `json:"question"`
	Context   []FactSnapshot `json:"context"`
	Expired   bool           `json:"expired"`
	ExpiredBy string         `json:"expired_by,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}

// VerifyFailure 记录一次核对失败，同时保留回答快照版本与当前有效版本。
type VerifyFailure struct {
	AnswerID       string    `json:"answer_id"`
	FactID         string    `json:"fact_id"`
	Key            string    `json:"key"`
	AnswerVersion  int       `json:"answer_version"`
	CurrentVersion int       `json:"current_version"`
	AnswerValue    string    `json:"answer_value"`
	CurrentValue   string    `json:"current_value"`
	Reason         string    `json:"reason"`
	CheckedAt      time.Time `json:"checked_at"`
}

// Conflict 记录一次时间冲突（例如回溯性事实截断了旧事实的有效期）。
type Conflict struct {
	Kind      string    `json:"kind"` // retroactive / overlap
	NewFactID string    `json:"new_fact_id"`
	OldFactID string    `json:"old_fact_id,omitempty"`
	Key       string    `json:"key"`
	Detail    string    `json:"detail"`
	At        time.Time `json:"at"`
}
