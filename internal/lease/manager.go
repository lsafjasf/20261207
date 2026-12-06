// Package lease 管理逐句改派所需的资源租约。
//
// 改派一个句子前必须先持有该资源的有效租约，租约带 TTL，
// 可显式释放或由后台清理标记过期。
package lease

import (
	"errors"
	"time"

	"speakerdesk/domain"
	"speakerdesk/internal/idgen"
)

var (
	ErrResourceHeld = errors.New("lease: resource already held by another holder")
	ErrNotFound     = errors.New("lease: not found")
	ErrNotActive    = errors.New("lease: lease is not active")
)

// Manager 保存内存中的租约表，非并发安全，由上层服务加锁。
type Manager struct {
	leases map[string]*domain.Lease
	now    func() time.Time
}

func New(now func() time.Time) *Manager {
	if now == nil {
		now = time.Now
	}
	return &Manager{leases: map[string]*domain.Lease{}, now: now}
}

// Acquire 获取资源租约；若资源被其他持有者的有效租约占用则失败。
func (m *Manager) Acquire(resourceID, holder string, ttl time.Duration) (domain.Lease, error) {
	now := m.now()
	if cur, ok := m.leases[resourceID]; ok && cur.Status == domain.LeaseActive && cur.ExpiresAt.After(now) {
		if cur.Holder != holder {
			return domain.Lease{}, ErrResourceHeld
		}
		// 同一持有者重入：续租。
		cur.ExpiresAt = now.Add(ttl)
		return *cur, nil
	}
	l := &domain.Lease{
		ID:         idgen.New("lease"),
		ResourceID: resourceID,
		Holder:     holder,
		TTL:        ttl,
		AcquiredAt: now,
		ExpiresAt:  now.Add(ttl),
		Status:     domain.LeaseActive,
	}
	m.leases[resourceID] = l
	return *l, nil
}

// Validate 检查租约是否有效且持有者匹配。
func (m *Manager) Validate(leaseID, holder string) (domain.Lease, error) {
	for _, l := range m.leases {
		if l.ID != leaseID {
			continue
		}
		if l.Status != domain.LeaseActive || !l.ExpiresAt.After(m.now()) {
			return *l, ErrNotActive
		}
		if l.Holder != holder {
			return *l, ErrResourceHeld
		}
		return *l, nil
	}
	return domain.Lease{}, ErrNotFound
}

// Release 显式释放租约。
func (m *Manager) Release(leaseID, holder string) (domain.Lease, error) {
	for _, l := range m.leases {
		if l.ID != leaseID {
			continue
		}
		if l.Holder != holder {
			return *l, ErrResourceHeld
		}
		if l.Status == domain.LeaseActive {
			ts := m.now()
			l.ReleasedAt = &ts
			l.Status = domain.LeaseReleased
		}
		return *l, nil
	}
	return domain.Lease{}, ErrNotFound
}

// ExpireDue 把到期的活跃租约标记为过期，返回受影响的租约。
func (m *Manager) ExpireDue() []domain.Lease {
	now := m.now()
	var out []domain.Lease
	for _, l := range m.leases {
		if l.Status == domain.LeaseActive && !l.ExpiresAt.After(now) {
			l.Status = domain.LeaseExpired
			out = append(out, *l)
		}
	}
	return out
}

// List 返回全部租约副本。
func (m *Manager) List() []domain.Lease {
	out := make([]domain.Lease, 0, len(m.leases))
	for _, l := range m.leases {
		out = append(out, *l)
	}
	return out
}

// Load 用持久化状态重建租约表。
func (m *Manager) Load(leases []domain.Lease) {
	for i := range leases {
		l := leases[i]
		m.leases[l.ResourceID] = &l
	}
}
