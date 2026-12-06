package model

import "time"

// BBox 是笔迹区域在原始页面图像上的像素坐标。
type BBox struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// Candidate 是单个符号/缩写结合上下文产生的一个识别候选。
type Candidate struct {
	Value      string  `json:"value"`
	Confidence float64 `json:"confidence"`
	Source     string  `json:"source"`
}

// WordStatus 描述词条在审批流中的处理状态。
type WordStatus string

const (
	StatusPending   WordStatus = "pending"
	StatusRejected  WordStatus = "rejected"
	StatusConfirmed WordStatus = "confirmed"
	StatusFailed    WordStatus = "failed"
)

// Word 保留原始笔迹区域与识别版本；确认后笔迹区域不被覆盖。
type Word struct {
	ID             string      `json:"id"`
	PageID         string      `json:"pageId"`
	Order          int         `json:"order"`
	Token          string      `json:"token"`
	BBox           BBox        `json:"bbox"`
	InkRegionPath  string      `json:"inkRegionPath"`
	Candidates     []Candidate `json:"candidates"`
	Selected       string      `json:"selected,omitempty"`
	Status         WordStatus  `json:"status"`
	Stage          int         `json:"stage"`
	RecognitionVer int         `json:"recognitionVersion"`
	Source         string      `json:"source"`
	Manual         bool        `json:"manual"`
	ManualBy       string      `json:"manualBy,omitempty"`
	Annotation     string      `json:"annotation,omitempty"`
	AnnotatedBy    string      `json:"annotatedBy,omitempty"`
	ConfirmedBy    string      `json:"confirmedBy,omitempty"`
	ConfirmedAt    *time.Time  `json:"confirmedAt,omitempty"`
	CreatedAt      time.Time   `json:"createdAt"`
	UpdatedAt      time.Time   `json:"updatedAt"`
}

// Failure 记录识别失败，保留来源、状态与处理痕迹。
type Failure struct {
	ID           string     `json:"id"`
	PageID       string     `json:"pageId"`
	WordID       string     `json:"wordId,omitempty"`
	Token        string     `json:"token,omitempty"`
	Reason       string     `json:"reason"`
	Source       string     `json:"source"`
	Status       string     `json:"status"`
	RecognitionV int        `json:"recognitionVersion"`
	HandledBy    string     `json:"handledBy,omitempty"`
	HandledAt    *time.Time `json:"handledAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
}

// PageStage 是页面审批阶段：录入 -> 候选复核 -> 逐词确认 -> 完成。
type PageStage string

const (
	StageIngest    PageStage = "ingest"
	StageReview    PageStage = "candidate_review"
	StageConfirm   PageStage = "word_confirmation"
	StageCompleted PageStage = "completed"
)

// Page 聚合一个手写页面的原始图像、识别版本与词条。
type Page struct {
	ID             string    `json:"id"`
	NotebookID     string    `json:"notebookId"`
	PageNumber     int       `json:"pageNumber"`
	Title          string    `json:"title"`
	ImagePath      string    `json:"imagePath"`
	Stage          PageStage `json:"stage"`
	RecognitionVer int       `json:"recognitionVersion"`
	SampleKind     string    `json:"sampleKind,omitempty"`
	Source         string    `json:"source"`
	CreatedAt      time.Time `json:"createdAt"`
	UpdatedAt      time.Time `json:"updatedAt"`
}

// ManualWord 是人工录入的词条，独立留存并可并入页面候选。
type ManualWord struct {
	ID        string    `json:"id"`
	PageID    string    `json:"pageId"`
	Value     string    `json:"value"`
	BBox      BBox      `json:"bbox"`
	CreatedBy string    `json:"createdBy"`
	Source    string    `json:"source"`
	CreatedAt time.Time `json:"createdAt"`
}

// AuditEvent 记录所有写操作，便于按权限追溯。
type AuditEvent struct {
	ID        string      `json:"id"`
	Actor     string      `json:"actor"`
	Role      string      `json:"role"`
	Action    string      `json:"action"`
	Resource  string      `json:"resource"`
	Detail    interface{} `json:"detail,omitempty"`
	CreatedAt time.Time   `json:"createdAt"`
}

// Stages 给出页面阶段的固定顺序，供逐阶段审批推进。
var Stages = []PageStage{StageIngest, StageReview, StageConfirm, StageCompleted}

// StageIndex 返回阶段下标，未知阶段返回 -1。
func StageIndex(s PageStage) int {
	for i, v := range Stages {
		if v == s {
			return i
		}
	}
	return -1
}
