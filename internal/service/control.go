package service

import (
	"errors"
	"time"

	"speakerdesk/domain"
	"speakerdesk/internal/idgen"
	"speakerdesk/internal/summary"
)

var (
	ErrCheckpointNotFound = errors.New("service: checkpoint not found")
	ErrCheckpointUsed     = errors.New("service: checkpoint already restored")
)

// ReassignRequest 是逐句改派的控制入口参数。
type ReassignRequest struct {
	UtteranceID  string
	SpeakerID    string // 空串表示重新置为未归属
	LeaseID      string
	Holder       string
	CheckpointID string
	Reason       string
	Source       domain.CandidateSource
	Confidence   float64
}

// AcquireLease 获取句子资源租约，resource 形如 utterance:<id>。
func (s *Service) AcquireLease(resourceID, holder string, ttl time.Duration) (domain.Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if ttl <= 0 {
		ttl = s.cfg.DefaultTTL
	}
	l, err := s.leases.Acquire(resourceID, holder, ttl)
	if err != nil {
		return l, err
	}
	return l, s.persist()
}

// ReleaseLease 显式释放租约。
func (s *Service) ReleaseLease(leaseID, holder string) (domain.Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, err := s.leases.Release(leaseID, holder)
	if err != nil {
		return l, err
	}
	return l, s.persist()
}

// Leases 返回全部租约（含处理状态）。
func (s *Service) Leases() []domain.Lease {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.leases.List()
}

// CreateCheckpoint 保存当前全部锚点快照，作为逐句改派的控制入口。
func (s *Service) CreateCheckpoint(reason string) (domain.Checkpoint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := domain.Checkpoint{
		ID:        idgen.New("cp"),
		Reason:    reason,
		CreatedAt: s.now(),
		Anchors:   s.store.Snapshot(),
	}
	s.checkpoints = append(s.checkpoints, cp)
	return cp, s.persist()
}

// Checkpoints 返回检查点列表。
func (s *Service) Checkpoints() []domain.Checkpoint {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.Checkpoint, len(s.checkpoints))
	copy(out, s.checkpoints)
	return out
}

// Reassign 在持有有效租约、并基于检查点的前提下逐句改派锚点。
// 旧锚点作为修订保留并落盘，摘要只重算受影响的说话人。
func (s *Service) Reassign(req ReassignRequest) (domain.Revision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	u, err := s.store.Get(req.UtteranceID)
	if err != nil {
		return domain.Revision{}, err
	}
	if _, err := s.leases.Validate(req.LeaseID, req.Holder); err != nil {
		return domain.Revision{}, errors.Join(ErrLeaseRequired, err)
	}
	cp, err := s.findCheckpoint(req.CheckpointID)
	if err != nil {
		return domain.Revision{}, err
	}

	src := req.Source
	if src == "" {
		src = domain.SourceManual
	}
	conf := req.Confidence
	if conf == 0 && req.SpeakerID != "" {
		conf = 0.95
	}
	old, next, err := s.store.Reassign(req.UtteranceID, req.SpeakerID, src, conf, s.now())
	if err != nil {
		return domain.Revision{}, err
	}
	s.markDirty(old.SpeakerID, next.SpeakerID)
	s.summaries.RecomputeDirty(s.store.List(), s.speakerMap())

	rev := domain.Revision{
		ID:            idgen.New("rev"),
		UtteranceID:   u.ID,
		FromSpeakerID: old.SpeakerID,
		ToSpeakerID:   next.SpeakerID,
		FromStatus:    old.Status,
		ToStatus:      next.Status,
		Source:        src,
		Reason:        req.Reason,
		Actor:         req.Holder,
		CheckpointID:  cp.ID,
		LeaseID:       req.LeaseID,
		CreatedAt:     s.now(),
	}
	if err := s.revisions.Append(rev); err != nil {
		return rev, err
	}
	return rev, s.persist()
}

// RestoreCheckpoint 回滚到检查点快照；仅受影响句触发修订与摘要重算。
func (s *Service) RestoreCheckpoint(checkpointID, actor, reason string) ([]domain.Revision, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	cpIdx := -1
	for i := range s.checkpoints {
		if s.checkpoints[i].ID == checkpointID {
			cpIdx = i
			break
		}
	}
	if cpIdx < 0 {
		return nil, ErrCheckpointNotFound
	}
	if s.checkpoints[cpIdx].Restored {
		return nil, ErrCheckpointUsed
	}

	before := map[string]domain.Anchor{}
	for _, u := range s.store.List() {
		before[u.ID] = u.Anchor
	}
	affected := s.store.Restore(s.checkpoints[cpIdx].Anchors, s.now())

	var dirty []string
	revs := make([]domain.Revision, 0, len(affected))
	for _, uid := range affected {
		old := before[uid]
		next, _ := s.store.Get(uid)
		dirty = append(dirty, old.SpeakerID, next.Anchor.SpeakerID)
		rev := domain.Revision{
			ID:            idgen.New("rev"),
			UtteranceID:   uid,
			FromSpeakerID: old.SpeakerID,
			ToSpeakerID:   next.Anchor.SpeakerID,
			FromStatus:    old.Status,
			ToStatus:      next.Anchor.Status,
			Source:        domain.SourceManual,
			Reason:        reason,
			Actor:         actor,
			CheckpointID:  checkpointID,
			CreatedAt:     s.now(),
		}
		if err := s.revisions.Append(rev); err != nil {
			return revs, err
		}
		revs = append(revs, rev)
	}
	for _, id := range dirty {
		s.summaries.MarkDirty(id)
	}
	s.summaries.RecomputeDirty(s.store.List(), s.speakerMap())
	s.checkpoints[cpIdx].Restored = true
	return revs, s.persist()
}

func (s *Service) findCheckpoint(id string) (domain.Checkpoint, error) {
	for _, cp := range s.checkpoints {
		if cp.ID == id {
			if cp.Restored {
				return cp, ErrCheckpointUsed
			}
			return cp, nil
		}
	}
	return domain.Checkpoint{}, ErrCheckpointNotFound
}

func (s *Service) markDirty(ids ...string) {
	for _, id := range ids {
		if id != "" {
			s.summaries.MarkDirty(id)
		}
	}
}

// Revisions 返回修订记录（保留旧值）。
func (s *Service) Revisions() []domain.Revision {
	return s.revisions.List()
}

// Summaries 返回当前按说话人聚合的摘要。
func (s *Service) Summaries() []summary.SpeakerSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.summaries.All()
}
