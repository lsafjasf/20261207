package memory

import (
	"errors"
	"fmt"
	"time"
)

// Role grants permissions over the store.
type Role string

const (
	RoleUser     Role = "user"     // may read/write own task entries
	RoleOperator Role = "operator" // may run cleanup and approve extensions
)

// ErrPermission is returned when an actor lacks the required role.
var ErrPermission = errors.New("permission denied")

// Lease is a resource lease held by a task; cleanup verifies that all
// leases of the task are released or expired before purging memory.
type Lease struct {
	ID         string    `json:"id"`
	TaskID     string    `json:"taskId"`
	Resource   string    `json:"resource"`
	ExpiresAt  time.Time `json:"expiresAt"`
	ReleasedAt time.Time `json:"releasedAt,omitempty"`
}

// Active reports whether the lease is still held at t.
func (l Lease) Active(t time.Time) bool {
	return l.ReleasedAt.IsZero() && t.Before(l.ExpiresAt)
}

// PermissionChecker verifies actor roles.
type PermissionChecker interface {
	HasRole(actor string, role Role) bool
}

// RoleMap is a simple in-memory PermissionChecker.
type RoleMap map[string][]Role

// HasRole implements PermissionChecker.
func (m RoleMap) HasRole(actor string, role Role) bool {
	for _, r := range m[actor] {
		if r == role {
			return true
		}
	}
	return false
}

// RequireRole returns ErrPermission unless actor holds role.
func RequireRole(p PermissionChecker, actor string, role Role) error {
	if p == nil || !p.HasRole(actor, role) {
		return fmt.Errorf("%w: %q lacks role %q", ErrPermission, actor, role)
	}
	return nil
}
