package service

import (
	"feedback/deckpatch/internal/domain"
	"feedback/deckpatch/internal/store"
)

func leaseResource(deckID, pageID string) string {
	return "deck:" + deckID + "|page:" + pageID
}

// acquireLease 为持有人占用页面资源；存在他人未过期租约时冲突。
func (s *Service) acquireLease(deckID, pageID, holder string) (domain.Lease, error) {
	rows, err := store.Load[domain.Lease](s.store, store.TableLeases)
	if err != nil {
		return domain.Lease{}, err
	}
	resource := leaseResource(deckID, pageID)
	now := s.now()
	for _, l := range rows {
		if l.Resource == resource && !l.Released && l.Holder != holder && now.Before(l.ExpiresAt) {
			return domain.Lease{}, ErrLeaseHeld
		}
	}
	lease := domain.Lease{
		ID:         s.newID("lease"),
		Resource:   resource,
		ResourceID: pageID,
		Holder:     holder,
		AcquiredAt: now,
		ExpiresAt:  now.Add(s.leaseTTL),
	}
	rows = append(rows, lease)
	if err := store.Save(s.store, store.TableLeases, rows); err != nil {
		return domain.Lease{}, err
	}
	return lease, nil
}

// verifyLease 核对持有人持有有效租约。
func (s *Service) verifyLease(leaseID, holder string) (*domain.Lease, error) {
	rows, err := store.Load[domain.Lease](s.store, store.TableLeases)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		if rows[i].ID != leaseID {
			continue
		}
		l := &rows[i]
		if l.Released {
			return nil, ErrInvalidLease
		}
		if l.Holder != holder {
			return nil, ErrLeaseHeld
		}
		if !s.now().Before(l.ExpiresAt) {
			return nil, ErrLeaseExpired
		}
		return l, nil
	}
	return nil, ErrInvalidLease
}

// releaseLease 释放租约；已释放或已过期均视为无效。
func (s *Service) releaseLease(leaseID, holder string) error {
	rows, err := store.Load[domain.Lease](s.store, store.TableLeases)
	if err != nil {
		return err
	}
	for i := range rows {
		if rows[i].ID != leaseID {
			continue
		}
		if rows[i].Holder != holder {
			return ErrLeaseHeld
		}
		if rows[i].Released {
			return ErrInvalidLease
		}
		rows[i].Released = true
		return store.Save(s.store, store.TableLeases, rows)
	}
	return ErrInvalidLease
}

// ListLeases 暴露租约状态，便于审计与核对。
func (s *Service) ListLeases() ([]domain.Lease, error) {
	return store.Load[domain.Lease](s.store, store.TableLeases)
}
