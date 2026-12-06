package service

import (
	"speakerdesk/domain"
)

// Speakers 返回已注册说话人。
func (s *Service) Speakers() []domain.Speaker {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.store.Speakers()
}

// ExpireLeases 清理到期租约，供后台定时调用。
func (s *Service) ExpireLeases() ([]domain.Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	expired := s.leases.ExpireDue()
	if len(expired) == 0 {
		return expired, nil
	}
	return expired, s.persist()
}

// RevisionsPath 返回修订 JSON 文件路径。
func (s *Service) RevisionsPath() string {
	return s.cfg.RevisionsPath
}

// StatePath 返回状态 JSON 文件路径。
func (s *Service) StatePath() string {
	return s.cfg.StatePath
}
