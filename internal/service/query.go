package service

import "redaction-gateway/internal/domain"

func (s *Service) GetCase(caseID string) (*domain.Case, error) {
	return s.store.GetCase(caseID)
}

func (s *Service) ListCases() []*domain.Case {
	return s.store.ListCases()
}

func (s *Service) ListReceipts() []domain.Receipt {
	return s.store.ListReceipts()
}
