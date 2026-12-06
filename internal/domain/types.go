package domain

import "time"

// Phase 表示批注在受理流水线中的阶段状态。
type Phase string

const (
	PhaseReceived Phase = "received" // 已收到，等待受理
	PhaseIngested Phase = "ingested" // 已受理，补丁完成定位与校验
	PhaseAccepted Phase = "accepted" // 已接受，局部补丁已应用
	PhaseRejected Phase = "rejected" // 已拒绝，页面已恢复到受理前快照
	PhaseInvalid  Phase = "invalid"  // 证据撤回，关联页面失效
)

// EvidenceStatus 证据版本的状态。
type EvidenceStatus string

const (
	EvidenceActive    EvidenceStatus = "active"
	EvidenceWithdrawn EvidenceStatus = "withdrawn"
)

// PageStatus 页面状态。
type PageStatus string

const (
	PageActive  PageStatus = "active"
	PageInvalid PageStatus = "invalid"
)

// Layout 是文本框的人工排版信息，补丁流程不得覆盖这些字段。
type Layout struct {
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

// TextBox 是页面内的文本框。Manual 为 true 时表示人工排版，
// 局部更新只允许改文本内容，不允许改 Layout/Style。
type TextBox struct {
	ID      string            `json:"id"`
	Manual  bool              `json:"manual"`
	Layout  Layout            `json:"layout"`
	Style   string            `json:"style,omitempty"`
	Content map[string]string `json:"content"`
}

// Page 是演示稿中的单页。
type Page struct {
	ID      string     `json:"id"`
	DeckID  string     `json:"deckId"`
	Version int        `json:"version"`
	Status  PageStatus `json:"status"`
	Boxes   []TextBox  `json:"boxes"`
}

// Deck 是一份演示稿。
type Deck struct {
	ID          string  `json:"id"`
	Title       string  `json:"title"`
	PageVersion int     `json:"pageVersion"`
	Pages       []*Page `json:"pages"`
}

// PhaseEvent 记录一次阶段流转。
type PhaseEvent struct {
	Phase  Phase     `json:"phase"`
	At     time.Time `json:"at"`
	Detail string    `json:"detail,omitempty"`
}

// Annotation 是一条针对某页某文本框的批注补丁。
type Annotation struct {
	ID              string       `json:"id"`
	DeckID          string       `json:"deckId"`
	PageID          string       `json:"pageId"`
	BoxID           string       `json:"boxId"`
	EvidenceID      string       `json:"evidenceId"`
	EvidenceVersion int          `json:"evidenceVersion"`
	Lang            string       `json:"lang"`
	NewText         string       `json:"newText"`
	Source          string       `json:"source"`
	Phase           Phase        `json:"phase"`
	Applied         bool         `json:"applied"`
	SnapshotID      string       `json:"snapshotId,omitempty"`
	RollbackID      string       `json:"rollbackId,omitempty"`
	LeaseID         string       `json:"leaseId,omitempty"`
	Events          []PhaseEvent `json:"events"`
	CreatedAt       time.Time    `json:"createdAt"`
	UpdatedAt       time.Time    `json:"updatedAt"`
}

// Evidence 是支撑批注的证据版本。
type Evidence struct {
	ID        string         `json:"id"`
	Version   int            `json:"version"`
	Status    EvidenceStatus `json:"status"`
	Title     string         `json:"title,omitempty"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

// PageSnapshot 留存旧版页面，供拒绝后恢复。
type PageSnapshot struct {
	ID           string    `json:"id"`
	DeckID       string    `json:"deckId"`
	PageID       string    `json:"pageId"`
	AnnotationID string    `json:"annotationId"`
	Page         Page      `json:"page"`
	CreatedAt    time.Time `json:"createdAt"`
}

// RollbackPoint 是一次可追溯的回退点。
type RollbackPoint struct {
	ID           string    `json:"id"`
	DeckID       string    `json:"deckId"`
	PageID       string    `json:"pageId"`
	AnnotationID string    `json:"annotationId"`
	SnapshotID   string    `json:"snapshotId"`
	Reason       string    `json:"reason"`
	CreatedAt    time.Time `json:"createdAt"`
}

// Lease 是针对批注处理期间占用资源的租约。
type Lease struct {
	ID         string    `json:"id"`
	Resource   string    `json:"resource"`
	ResourceID string    `json:"resourceId"`
	Holder     string    `json:"holder"`
	AcquiredAt time.Time `json:"acquiredAt"`
	ExpiresAt  time.Time `json:"expiresAt"`
	Released   bool      `json:"released"`
}
