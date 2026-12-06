// Package memory merges multiple session summaries into one long-term memory
// store. Facts, preferences and temporary tasks are kept as distinct kinds:
// temporary context can never be promoted into a long-term fact without an
// explicit, stepwise-confirmed operation. Every durable record is persisted
// as a JSON file under the data directory.
package memory

import (
	"crypto/sha256"
	"encoding/hex"
	"time"
)

// Kind is the type of a memory statement. The three kinds must never be
// silently mixed during dedup, merge or split.
type Kind string

const (
	KindFact       Kind = "fact"       // 长期事实
	KindPreference Kind = "preference" // 稳定偏好
	KindTask       Kind = "task"       // 临时任务 / 临时上下文
)

// Valid reports whether k is one of the supported memory kinds.
func (k Kind) Valid() bool {
	switch k {
	case KindFact, KindPreference, KindTask:
		return true
	default:
		return false
	}
}

// LongTerm reports whether the kind belongs to the durable memory set.
// Tasks are temporary context and are excluded until an explicit promotion.
func (k Kind) LongTerm() bool { return k == KindFact || k == KindPreference }

// MemoryStatus is the lifecycle state of a memory record.
type MemoryStatus string

const (
	StatusActive     MemoryStatus = "active"     // 当前有效记忆
	StatusConflicted MemoryStatus = "conflicted" // 与同主题旧摘要冲突，等待裁决
	StatusSuperseded MemoryStatus = "superseded" // 被更新版本或冲突裁决取代
	StatusMerged     MemoryStatus = "merged"     // 已合并进另一条记忆
	StatusSplit      MemoryStatus = "split"      // 已拆分为多条记忆
)

// SessionStatus tracks the contribution lifecycle of a source session.
type SessionStatus string

const (
	SessionActive  SessionStatus = "active"
	SessionDeleted SessionStatus = "deleted"
)

// Session is one conversation/summary source. A deleted session is a
// tombstone: it can never contribute new memories again, even if the same
// narrative is replayed by the local mock.
type Session struct {
	ID          string        `json:"id"`
	Source      string        `json:"source"`
	Label       string        `json:"label,omitempty"`
	Status      SessionStatus `json:"status"`
	CreatedAt   time.Time     `json:"created_at"`
	DeletedAt   *time.Time    `json:"deleted_at,omitempty"`
	IngestCount int           `json:"ingest_count"`
	ItemCount   int           `json:"item_count"`
}

// SourceRef records one occurrence of a statement inside a session summary.
// The pair (SessionID, ItemID) is the event-level idempotency key.
type SourceRef struct {
	SessionID string    `json:"session_id"`
	Source    string    `json:"source"`
	ItemID    string    `json:"item_id"`
	SeenAt    time.Time `json:"seen_at"`
}

// Memory is one deduplicated long-term (or temporary) memory record.
type Memory struct {
	ID          string       `json:"id"`
	Kind        Kind         `json:"kind"`
	Text        string       `json:"text"`
	Fingerprint string       `json:"fingerprint"`
	Topic       string       `json:"topic,omitempty"`
	Value       string       `json:"value,omitempty"`
	Status      MemoryStatus `json:"status"`
	Temporary   bool         `json:"temporary"`
	ExpiresAt   *time.Time   `json:"expires_at,omitempty"`
	Sources     []SourceRef  `json:"sources"`
	Occurrences int          `json:"occurrences"`
	Version     int          `json:"version"`
	Tags        []string     `json:"tags,omitempty"`
	FirstSeenAt time.Time    `json:"first_seen_at"`
	LastSeenAt  time.Time    `json:"last_seen_at"`
	UpdatedAt   time.Time    `json:"updated_at"`

	// Relation links used by split/merge/conflict operations.
	MergedInto   string   `json:"merged_into,omitempty"`
	SupersededBy string   `json:"superseded_by,omitempty"`
	SplitInto    []string `json:"split_into,omitempty"`

	// Promotion provenance for task -> long-term conversions.
	PromotedBy string     `json:"promoted_by,omitempty"`
	PromotedAt *time.Time `json:"promoted_at,omitempty"`
}

// MemoryRef is the compact projection stored inside a historical snapshot.
type MemoryRef struct {
	ID          string       `json:"id"`
	Kind        Kind         `json:"kind"`
	Status      MemoryStatus `json:"status"`
	Version     int          `json:"version"`
	Fingerprint string       `json:"fingerprint"`
}

// Snapshot is a point-in-time digest of the whole memory set.
type Snapshot struct {
	Label  string      `json:"label"`
	At     time.Time   `json:"at"`
	Digest string      `json:"digest"`
	Refs   []MemoryRef `json:"refs"`
}

// DigestRefs computes the stable SHA-256 digest of a memory projection.
func DigestRefs(refs []MemoryRef) string {
	canonical := make([]MemoryRef, len(refs))
	copy(canonical, refs)
	sortRefs(canonical)
	h := sha256.New()
	for _, ref := range canonical {
		h.Write([]byte(ref.ID))
		h.Write([]byte{0})
		h.Write([]byte(ref.Kind))
		h.Write([]byte{0})
		h.Write([]byte(ref.Status))
		h.Write([]byte{0})
		h.Write([]byte(ref.Fingerprint))
		h.Write([]byte{0})
	}
	sum := h.Sum(nil)
	return hex.EncodeToString(sum)[:16]
}
