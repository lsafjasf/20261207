package memoryexport

import "time"

type Service struct {
	store    *Store
	now      func() time.Time
	producer string
}

func NewService() *Service {
	return &Service{
		store:    NewStore(),
		now:      func() time.Time { return time.Now().UTC() },
		producer: "memoryexport-go1.24",
	}
}

func NewServiceWithStore(store *Store) *Service {
	service := NewService()
	if store != nil {
		service.store = store
	}
	return service
}

func (s *Service) Store() *Store {
	return s.store
}
