// Package anchor 维护每句转写的说话人锚点。
//
// 重连后新转写会覆盖文本与时间区间，但已有的说话人锚点保持稳定，
// 低置信发言保持未归属，等待显式的人工或程序化改派。
package anchor

import (
	"errors"
	"time"

	"speakerdesk/domain"
)

var (
	ErrNotFound       = errors.New("anchor: utterance not found")
	ErrSpeakerUnknown = errors.New("anchor: unknown speaker")
)

// Store 保存所有句子及其锚点，非并发安全，由上层服务加锁。
type Store struct {
	speakers   map[string]domain.Speaker
	utterances map[string]*domain.Utterance
	order      []string
}

func New() *Store {
	return &Store{
		speakers:   map[string]domain.Speaker{},
		utterances: map[string]*domain.Utterance{},
	}
}

// AddSpeaker 注册一个已知说话人。
func (s *Store) AddSpeaker(sp domain.Speaker) {
	s.speakers[sp.ID] = sp
}

func (s *Store) Speaker(id string) (domain.Speaker, bool) {
	sp, ok := s.speakers[id]
	return sp, ok
}

func (s *Store) Speakers() []domain.Speaker {
	out := make([]domain.Speaker, 0, len(s.speakers))
	for _, sp := range s.speakers {
		out = append(out, sp)
	}
	return out
}

// IngestResult 描述一次转写摄入的结果。
type IngestResult struct {
	Created int
	Updated int
}

// Ingest 摄入（重连后的）转写片段：已存在的句子只更新文本与时间，
// 锚点不动；新句子以未归属锚点创建。
func (s *Store) Ingest(segs []domain.Segment, now time.Time) IngestResult {
	res := IngestResult{}
	for _, seg := range segs {
		if u, ok := s.utterances[seg.ID]; ok {
			u.Text = seg.Text
			u.StartMs = seg.StartMs
			u.EndMs = seg.EndMs
			u.UpdatedAt = now
			res.Updated++
			continue
		}
		u := &domain.Utterance{
			ID:      seg.ID,
			Text:    seg.Text,
			StartMs: seg.StartMs,
			EndMs:   seg.EndMs,
			Anchor: domain.Anchor{
				Status:    domain.AnchorUnassigned,
				UpdatedAt: now,
			},
			CreatedAt: now,
			UpdatedAt: now,
		}
		s.utterances[seg.ID] = u
		s.order = append(s.order, seg.ID)
		res.Created++
	}
	return res
}

// Get 返回句子副本。
func (s *Store) Get(id string) (domain.Utterance, error) {
	u, ok := s.utterances[id]
	if !ok {
		return domain.Utterance{}, ErrNotFound
	}
	return *u, nil
}

// List 按摄入顺序返回全部句子副本。
func (s *Store) List() []domain.Utterance {
	out := make([]domain.Utterance, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, *s.utterances[id])
	}
	return out
}

// AddCandidate 为句子追加一个候选。
func (s *Store) AddCandidate(uid string, c domain.Candidate) error {
	u, ok := s.utterances[uid]
	if !ok {
		return ErrNotFound
	}
	u.Candidates = append(u.Candidates, c)
	u.UpdatedAt = c.CreatedAt
	return nil
}

// DecideCandidate 把候选标记为接受或拒绝，并返回更新后的候选。
func (s *Store) DecideCandidate(uid, candID string, accept bool, now time.Time) (domain.Candidate, error) {
	u, ok := s.utterances[uid]
	if !ok {
		return domain.Candidate{}, ErrNotFound
	}
	for i := range u.Candidates {
		c := &u.Candidates[i]
		if c.ID != candID {
			continue
		}
		if c.Status != domain.CandPending {
			return *c, errors.New("anchor: candidate already decided")
		}
		if accept {
			c.Status = domain.CandAccepted
		} else {
			c.Status = domain.CandRejected
		}
		c.DecidedAt = &now
		u.UpdatedAt = now
		return *c, nil
	}
	return domain.Candidate{}, errors.New("anchor: candidate not found")
}

// Reassign 逐句改派锚点，返回 (旧锚点, 新锚点)。
// 空 speakerID 表示重新置为未归属；mock 不会自动调用，只由控制入口触发。
func (s *Store) Reassign(uid, speakerID string, src domain.CandidateSource, confidence float64, now time.Time) (domain.Anchor, domain.Anchor, error) {
	u, ok := s.utterances[uid]
	if !ok {
		return domain.Anchor{}, domain.Anchor{}, ErrNotFound
	}
	if speakerID != "" {
		if _, ok := s.speakers[speakerID]; !ok {
			return domain.Anchor{}, domain.Anchor{}, ErrSpeakerUnknown
		}
	}
	old := u.Anchor
	next := domain.Anchor{
		SpeakerID:  speakerID,
		Confidence: confidence,
		Source:     src,
		UpdatedAt:  now,
	}
	if speakerID == "" {
		next.Status = domain.AnchorUnassigned
	} else {
		next.Status = domain.AnchorAssigned
	}
	u.Anchor = next
	u.UpdatedAt = now
	return old, next, nil
}

// Snapshot 返回当前全部锚点快照，用于检查点。
func (s *Store) Snapshot() map[string]domain.Anchor {
	snap := make(map[string]domain.Anchor, len(s.utterances))
	for id, u := range s.utterances {
		snap[id] = u.Anchor
	}
	return snap
}

// Restore 用检查点快照恢复锚点，返回受影响的句子 ID。
func (s *Store) Restore(snap map[string]domain.Anchor, now time.Time) []string {
	affected := make([]string, 0, len(snap))
	for id, a := range snap {
		u, ok := s.utterances[id]
		if !ok {
			continue
		}
		if u.Anchor.SpeakerID != a.SpeakerID || u.Anchor.Status != a.Status {
			affected = append(affected, id)
		}
		u.Anchor = a
		u.UpdatedAt = now
	}
	return affected
}

// Load 用持久化状态重建存储。
func (s *Store) Load(speakers []domain.Speaker, utterances []domain.Utterance) {
	for _, sp := range speakers {
		s.speakers[sp.ID] = sp
	}
	for _, u := range utterances {
		uc := u
		s.utterances[uc.ID] = &uc
		s.order = append(s.order, uc.ID)
	}
}
