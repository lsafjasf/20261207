// Package service 组装锚点、候选、租约、修订、检查点与摘要子系统，
// 对外暴露带检查点控制入口的逐句改派能力。
package service

import (
	"errors"
	"sync"
	"time"

	"speakerdesk/domain"
	"speakerdesk/internal/anchor"
	"speakerdesk/internal/candidate"
	"speakerdesk/internal/jsonstore"
	"speakerdesk/internal/lease"
	"speakerdesk/internal/revision"
	"speakerdesk/internal/summary"
)

var ErrLeaseRequired = errors.New("service: valid lease required for reassignment")

// Config 指定持久化路径与默认租约 TTL。
type Config struct {
	StatePath     string
	RevisionsPath string
	DefaultTTL    time.Duration
}

// Service 是系统门面，所有方法均在互斥锁内执行。
type Service struct {
	mu          sync.Mutex
	cfg         Config
	now         func() time.Time
	store       *anchor.Store
	mock        *candidate.Mock
	leases      *lease.Manager
	revisions   *revision.Store
	summaries   *summary.Engine
	checkpoints []domain.Checkpoint
	batches     []domain.CandidateBatch
}

// New 创建服务并从磁盘恢复状态与修订记录。
func New(cfg Config) (*Service, error) {
	now := time.Now
	if cfg.DefaultTTL == 0 {
		cfg.DefaultTTL = 30 * time.Second
	}
	rev, err := revision.Open(cfg.RevisionsPath)
	if err != nil {
		return nil, err
	}
	s := &Service{
		cfg:       cfg,
		now:       now,
		store:     anchor.New(),
		mock:      candidate.New(now),
		leases:    lease.New(now),
		revisions: rev,
		summaries: summary.New(now),
	}
	var st domain.State
	found, err := jsonstore.Load(cfg.StatePath, &st)
	if err != nil {
		return nil, err
	}
	if found {
		s.store.Load(st.Speakers, st.Utterances)
		s.checkpoints = st.Checkpoints
		s.batches = st.Batches
		s.leases.Load(st.Leases)
	}
	s.summaries.Rebuild(s.store.List(), s.speakerMap())
	return s, nil
}

func (s *Service) speakerMap() map[string]domain.Speaker {
	m := map[string]domain.Speaker{}
	for _, sp := range s.store.Speakers() {
		m[sp.ID] = sp
	}
	return m
}

// persist 在锁内把当前状态原子写入 JSON。
func (s *Service) persist() error {
	st := domain.State{
		Speakers:    s.store.Speakers(),
		Utterances:  s.store.List(),
		Checkpoints: s.checkpoints,
		Batches:     s.batches,
		Leases:      s.leases.List(),
		SavedAt:     s.now(),
	}
	return jsonstore.WriteAtomic(s.cfg.StatePath, st)
}

// AddSpeaker 注册说话人及其 mock 声纹向量。
func (s *Service) AddSpeaker(sp domain.Speaker, embedding []float64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.store.AddSpeaker(sp)
	if embedding != nil {
		s.mock.RegisterVoice(sp.ID, embedding)
	}
	return s.persist()
}

// BindSegmentVoice 绑定句子的声纹轨道（mock 用）。
func (s *Service) BindSegmentVoice(utteranceID string, embedding []float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mock.BindSegmentVoice(utteranceID, embedding)
}

// AddManualHint 录入人工归属线索（mock 用，仍需用户确认才生效）。
func (s *Service) AddManualHint(utteranceID, speakerID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mock.AddManualHint(utteranceID, speakerID)
}
