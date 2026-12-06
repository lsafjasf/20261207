package main

import "time"

// Memory 是一条跨语言偏好记忆：保留原句、来源语言和确认时间。
type Memory struct {
	ID           string                  `json:"id"`
	OriginalText string                  `json:"originalText"`
	SourceLang   string                  `json:"sourceLang"`
	ConfirmedAt  time.Time               `json:"confirmedAt"`
	Translations map[string]*Translation `json:"translations"` // lang -> 当前译法
	CreatedAt    time.Time               `json:"createdAt"`
	UpdatedAt    time.Time               `json:"updatedAt"`
}

// Translation 是某记忆在某种语言下的一个译法版本。
// References 记录语义上引用该译法的记忆 ID，旧译法变化时需重新计算。
type Translation struct {
	ID          string    `json:"id"`
	MemoryID    string    `json:"memoryId"`
	Lang        string    `json:"lang"`
	Text        string    `json:"text"`
	SemanticKey string    `json:"semanticKey"`
	Version     int       `json:"version"`
	Confidence  float64   `json:"confidence"`
	Source      string    `json:"source"` // "mock" 或 "human"
	References  []string  `json:"references"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// Candidate 是低置信翻译生成的候选，用户确认后才合并进记忆。
type Candidate struct {
	ID          string     `json:"id"`
	MemoryID    string     `json:"memoryId"`
	Lang        string     `json:"lang"`
	Text        string     `json:"text"`
	SemanticKey string     `json:"semanticKey"`
	Confidence  float64    `json:"confidence"`
	Status      string     `json:"status"` // pending / confirmed / rejected
	CreatedAt   time.Time  `json:"createdAt"`
	DecidedAt   *time.Time `json:"decidedAt,omitempty"`
}

// Conflict 记录“相似偏好但并非同一事实”的冲突。
type Conflict struct {
	ID            string    `json:"id"`
	MemoryID      string    `json:"memoryId"`
	TranslationID string    `json:"translationId"`
	OtherMemoryID string    `json:"otherMemoryId"`
	Reason        string    `json:"reason"`
	CreatedAt     time.Time `json:"createdAt"`
}

// Receipt 是每次变更的回执，与翻译版本、冲突记录一起持久化。
type Receipt struct {
	ID        string    `json:"id"`
	Action    string    `json:"action"`
	SubjectID string    `json:"subjectId"`
	Detail    string    `json:"detail"`
	CreatedAt time.Time `json:"createdAt"`
}

// Store 是全部持久化状态，整体写入 JSON 文件。
type Store struct {
	Memories   map[string]*Memory    `json:"memories"`
	Candidates map[string]*Candidate `json:"candidates"`
	Conflicts  map[string]*Conflict  `json:"conflicts"`
	Receipts   map[string]*Receipt   `json:"receipts"`
}

func newStore() *Store {
	return &Store{
		Memories:   map[string]*Memory{},
		Candidates: map[string]*Candidate{},
		Conflicts:  map[string]*Conflict{},
		Receipts:   map[string]*Receipt{},
	}
}
