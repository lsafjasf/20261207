package memory

import (
	"errors"
	"fmt"
)

// ErrAnswerNotFound 表示回答不存在。
var ErrAnswerNotFound = errors.New("answer not found")

// NewAnswer 用当前有效事实构建回答上下文并落快照（使用记录）。
// 已过期/被替代的事实不会进入新回答的上下文。
func (s *Service) NewAnswer(question string, keys []string) (*Answer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	a := &Answer{
		ID:        s.nextID("answer"),
		Question:  question,
		CreatedAt: now,
	}
	for _, k := range keys {
		f := s.currentLocked(k, now)
		if f == nil {
			return nil, fmt.Errorf("%w: %s", ErrNoValidFact, k)
		}
		a.Context = append(a.Context, FactSnapshot{
			FactID:  f.ID,
			Key:     f.Key,
			Value:   f.Value,
			Version: f.Version,
		})
	}
	s.answers = append(s.answers, a)
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return a, nil
}

// expireAnswersLocked 把引用了旧事实的回答标记为过期；快照保持旧值。
// 只有与旧事实相关的回答会过期，其余回答不受影响。
func (s *Service) expireAnswersLocked(oldFactID, newFactID string) {
	for _, a := range s.answers {
		if a.Expired {
			continue
		}
		for _, snap := range a.Context {
			if snap.FactID == oldFactID {
				a.Expired = true
				a.ExpiredBy = newFactID
				break
			}
		}
	}
}

// Answers 返回全部历史回答（含快照）。
func (s *Service) Answers() []*Answer {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*Answer, len(s.answers))
	copy(out, s.answers)
	return out
}

// Answer 按 ID 查询回答。
func (s *Service) Answer(id string) (*Answer, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.answers {
		if a.ID == id {
			return a, true
		}
	}
	return nil, false
}

// VerifyAnswer 核对回答快照与当前有效版本是否一致。
// 不一致时追加 VerifyFailure（含快照版本与当前版本）并落盘。
func (s *Service) VerifyAnswer(answerID string) ([]VerifyFailure, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var target *Answer
	for _, a := range s.answers {
		if a.ID == answerID {
			target = a
			break
		}
	}
	if target == nil {
		return nil, ErrAnswerNotFound
	}
	now := s.clock.Now()
	var failures []VerifyFailure
	for _, snap := range target.Context {
		cur := s.currentLocked(snap.Key, now)
		switch {
		case cur == nil:
			failures = append(failures, VerifyFailure{
				AnswerID:      target.ID,
				FactID:        snap.FactID,
				Key:           snap.Key,
				AnswerVersion: snap.Version,
				AnswerValue:   snap.Value,
				Reason:        "fact expired: no currently valid version",
				CheckedAt:     now,
			})
		case cur.ID != snap.FactID || cur.Version != snap.Version || cur.Value != snap.Value:
			failures = append(failures, VerifyFailure{
				AnswerID:       target.ID,
				FactID:         snap.FactID,
				Key:            snap.Key,
				AnswerVersion:  snap.Version,
				CurrentVersion: cur.Version,
				AnswerValue:    snap.Value,
				CurrentValue:   cur.Value,
				Reason:         "fact superseded: answer snapshot differs from current version",
				CheckedAt:      now,
			})
		}
	}
	s.failures = append(s.failures, failures...)
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return failures, nil
}

// Failures 返回全部核对失败记录。
func (s *Service) Failures() []VerifyFailure {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]VerifyFailure, len(s.failures))
	copy(out, s.failures)
	return out
}
