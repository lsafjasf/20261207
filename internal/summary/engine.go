// Package summary 维护按说话人聚合的摘要，并支持增量重算。
//
// 改派只影响个别句子，因此只重算受影响说话人的聚合，
// 而不是每次全量扫描全部句子。
package summary

import (
	"strings"
	"time"

	"speakerdesk/domain"
)

// SpeakerSummary 是单个说话人的聚合摘要。
type SpeakerSummary struct {
	SpeakerID    string    `json:"speakerId"`
	UtteranceIDs []string  `json:"utteranceIds"`
	Utterances   int       `json:"utterances"`
	Words        int       `json:"words"`
	TotalMs      int64     `json:"totalMs"`
	RecomputedAt time.Time `json:"recomputedAt"`
}

// Engine 缓存每个说话人的摘要及脏标记。
type Engine struct {
	cache map[string]*SpeakerSummary
	dirty map[string]bool
	now   func() time.Time
}

func New(now func() time.Time) *Engine {
	if now == nil {
		now = time.Now
	}
	return &Engine{
		cache: map[string]*SpeakerSummary{},
		dirty: map[string]bool{},
		now:   now,
	}
}

// MarkDirty 标记受影响的说话人需要重算。空串表示“未归属”桶。
func (e *Engine) MarkDirty(speakerIDs ...string) {
	for _, id := range speakerIDs {
		e.dirty[id] = true
	}
}

// RecomputeDirty 只重算脏说话人的摘要，返回本次重算的说话人 ID。
func (e *Engine) RecomputeDirty(utterances []domain.Utterance, speakers map[string]domain.Speaker) []string {
	recomputed := make([]string, 0, len(e.dirty))
	for id := range e.dirty {
		e.recomputeOne(id, utterances, speakers)
		recomputed = append(recomputed, id)
	}
	e.dirty = map[string]bool{}
	return recomputed
}

func (e *Engine) recomputeOne(id string, utterances []domain.Utterance, speakers map[string]domain.Speaker) {
	sum := &SpeakerSummary{SpeakerID: id, RecomputedAt: e.now()}
	for _, u := range utterances {
		if u.Anchor.Status != domain.AnchorAssigned || u.Anchor.SpeakerID != id {
			continue
		}
		sum.UtteranceIDs = append(sum.UtteranceIDs, u.ID)
		sum.Utterances++
		sum.Words += len(strings.Fields(u.Text))
		if u.EndMs > u.StartMs {
			sum.TotalMs += u.EndMs - u.StartMs
		}
	}
	if sum.Utterances == 0 {
		delete(e.cache, id)
		return
	}
	e.cache[id] = sum
}

// Get 返回某说话人的缓存摘要（可能为 nil）。
func (e *Engine) Get(speakerID string) *SpeakerSummary {
	return e.cache[speakerID]
}

// All 返回全部缓存摘要的副本。
func (e *Engine) All() []SpeakerSummary {
	out := make([]SpeakerSummary, 0, len(e.cache))
	for _, s := range e.cache {
		out = append(out, *s)
	}
	return out
}

// Rebuild 全量重建（启动或回滚后使用）。
func (e *Engine) Rebuild(utterances []domain.Utterance, speakers map[string]domain.Speaker) {
	e.cache = map[string]*SpeakerSummary{}
	e.dirty = map[string]bool{}
	seen := map[string]bool{}
	for _, u := range utterances {
		if u.Anchor.Status == domain.AnchorAssigned {
			seen[u.Anchor.SpeakerID] = true
		}
	}
	for id := range seen {
		e.recomputeOne(id, utterances, speakers)
	}
}
