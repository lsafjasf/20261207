package service

import (
	"speakerdesk/domain"
	"speakerdesk/internal/anchor"
	"speakerdesk/internal/candidate"
	"speakerdesk/internal/idgen"
)

// Ingest 摄入重连后的转写批次。已存在句子的文本/时间可被新转写覆盖，
// 但其说话人锚点保持不变；新句子以未归属创建。
func (s *Service) Ingest(segs []domain.Segment) (anchor.IngestResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res := s.store.Ingest(segs, s.now())
	if err := s.persist(); err != nil {
		return res, err
	}
	return res, nil
}

// GenerateCandidates 为单句调用本地 mock 生成候选。
//
// 候选只追加为 pending，不修改锚点：低置信发言保持未归属，
// 生成批次会记录来源、处理状态及当时的资源租约。
func (s *Service) GenerateCandidates(utteranceID, leaseID string) (candidate.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	u, err := s.store.Get(utteranceID)
	if err != nil {
		return candidate.Result{}, err
	}
	res := s.mock.Generate(u, s.store.Speakers(), s.store.List())
	for _, c := range res.Candidates {
		if err := s.store.AddCandidate(utteranceID, c); err != nil {
			return res, err
		}
	}
	s.batches = append(s.batches, domain.CandidateBatch{
		ID:            idgen.New("batch"),
		UtteranceID:   utteranceID,
		Sources:       res.Sources,
		GeneratedAt:   s.now(),
		LeaseID:       leaseID,
		LowConfidence: res.LowConfidence,
	})
	if err := s.persist(); err != nil {
		return res, err
	}
	return res, nil
}

// DecideCandidate 接受或拒绝某个候选。接受候选只是记录处理状态，
// 真正的锚点改派仍需通过带租约与检查点的 Reassign 完成。
func (s *Service) DecideCandidate(utteranceID, candidateID string, accept bool) (domain.Candidate, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.store.DecideCandidate(utteranceID, candidateID, accept, s.now())
	if err != nil {
		return c, err
	}
	if err := s.persist(); err != nil {
		return c, err
	}
	return c, nil
}

// Utterance 返回单句详情。
func (s *Service) Utterance(id string) (domain.Utterance, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.Get(id)
}

// Utterances 返回全部句子。
func (s *Service) Utterances() []domain.Utterance {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.List()
}

// Batches 返回候选生成批次（含来源、处理状态、租约）。
func (s *Service) Batches() []domain.CandidateBatch {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]domain.CandidateBatch, len(s.batches))
	copy(out, s.batches)
	return out
}
