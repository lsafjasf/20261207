package memoryexport

import (
	"time"
)

const (
	MockTenantID = "tenant-local-mock"
	MockPurpose  = "tenant-migration"
	MockOwnerID  = "user-alice"
)

func (s *Service) SeedMock(tenantID string) error {
	if tenantID == "" {
		tenantID = MockTenantID
	}
	base := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	memories := []Memory{
		{
			ID:        "mem-private-alice",
			TenantID:  tenantID,
			OwnerID:   MockOwnerID,
			Scope:     ScopePrivate,
			Kind:      "preference",
			Title:     "Alice 的个人偏好（mock）",
			Content:   "联系人 mock.alice@example.test，电话 +86 138 0000 0000，偏好中文摘要。",
			Purposes:  []string{MockPurpose, "support"},
			Version:   9,
			CreatedAt: base,
			UpdatedAt: base.Add(2 * time.Hour),
			SensitiveFields: map[string]string{
				"email":     "mock.alice@example.test",
				"phone":     "+86 138 0000 0000",
				"api_token": "sk-local-mock-0123456789abcdef",
			},
		},
		{
			ID:        "mem-team-bob",
			TenantID:  tenantID,
			OwnerID:   "user-bob",
			Scope:     ScopeTeam,
			Kind:      "project-note",
			Title:     "团队部署记录（mock）",
			Content:   "部署窗口为周五，凭据不得进入导出包。",
			Purposes:  []string{MockPurpose},
			Version:   10,
			CreatedAt: base,
			UpdatedAt: base.Add(3 * time.Hour),
			SensitiveFields: map[string]string{
				"deploy_token": "sk-local-mock-team-deploy",
			},
		},
		{
			ID:        "mem-private-carol",
			TenantID:  tenantID,
			OwnerID:   "user-carol",
			Scope:     ScopePrivate,
			Kind:      "contact",
			Title:     "Carol 的联系方式（mock）",
			Content:   "仅本人可见。",
			Purposes:  []string{MockPurpose},
			Version:   11,
			CreatedAt: base,
			UpdatedAt: base.Add(4 * time.Hour),
			SensitiveFields: map[string]string{
				"email": "mock.carol@example.test",
			},
		},
		{
			ID:        "mem-tenant-wide",
			TenantID:  tenantID,
			OwnerID:   "user-alice",
			Scope:     ScopeTenant,
			Kind:      "policy",
			Title:     "租户记忆策略（mock）",
			Content:   "记忆保留 180 天；删除墓碑永久优先。",
			Purposes:  []string{MockPurpose},
			Version:   12,
			CreatedAt: base,
			UpdatedAt: base.Add(5 * time.Hour),
		},
	}
	for _, memory := range memories {
		if _, err := s.store.AddMemory(memory); err != nil {
			return err
		}
	}
	executionResult := map[string]any{
		"status":        "passed",
		"matched_rows":  14,
		"email":         "mock.validation@example.test",
		"api_token":     "sk-local-mock-validation-0123456789",
		"authorization": "Bearer local-mock-token-0123456789",
		"details": map[string]any{
			"phone":      "+86 139 0000 0000",
			"operator":   "mock-auditor",
			"retry_hint": "retry after 30 seconds",
		},
	}
	runs := []ValidationRun{
		{
			ID:              "val-tombstone-priority",
			TenantID:        tenantID,
			OwnerID:         MockOwnerID,
			Scope:           ScopeTenant,
			Check:           "deletion-tombstone-priority",
			Status:          "passed",
			ExecutionResult: executionResult,
			Purposes:        []string{MockPurpose},
			Version:         13,
			ExecutedAt:      base.Add(6 * time.Hour),
		},
		{
			ID:              "val-purpose-scope",
			TenantID:        tenantID,
			OwnerID:         "user-bob",
			Scope:           ScopeTeam,
			Check:           "purpose-scope-enforcement",
			Status:          "passed",
			ExecutionResult: map[string]any{"status": "passed", "checked_records": 4},
			Purposes:        []string{MockPurpose},
			Version:         14,
			ExecutedAt:      base.Add(7 * time.Hour),
		},
	}
	for _, run := range runs {
		if _, err := s.store.AddValidationRun(run); err != nil {
			return err
		}
	}
	tombstones := []Tombstone{
		{
			MemoryID:  "mem-deleted-old",
			TenantID:  tenantID,
			Version:   1,
			DeletedAt: base.Add(8 * time.Hour),
			Reason:    "user requested deletion",
			Source:    "local-mock",
		},
		{
			MemoryID:  "mem-deleted-older",
			TenantID:  tenantID,
			Version:   2,
			DeletedAt: base.Add(9 * time.Hour),
			Reason:    "retention policy",
			Source:    "local-mock",
		},
	}
	for _, tombstone := range tombstones {
		if _, err := s.store.AddTombstone(tombstone); err != nil {
			return err
		}
	}
	grants := []AuthorizationGrant{
		{
			ID:           "auth-alice-v1",
			TenantID:     tenantID,
			SubjectID:    MockOwnerID,
			Role:         RoleMember,
			MemoryScopes: []Scope{ScopePrivate},
			Purposes:     []string{MockPurpose},
			Version:      1,
			GrantedAt:    base.Add(10 * time.Hour),
		},
		{
			ID:           "auth-alice-v2",
			TenantID:     tenantID,
			SubjectID:    MockOwnerID,
			Role:         RoleMember,
			MemoryScopes: []Scope{ScopePrivate, ScopeTeam},
			Purposes:     []string{MockPurpose},
			Version:      2,
			GrantedAt:    base.Add(11 * time.Hour),
		},
		{
			ID:           "auth-bob-v1",
			TenantID:     tenantID,
			SubjectID:    "user-bob",
			Role:         RoleMember,
			MemoryScopes: []Scope{ScopeTeam},
			Purposes:     []string{MockPurpose},
			Version:      1,
			GrantedAt:    base.Add(12 * time.Hour),
			Revoked:      true,
		},
	}
	for _, grant := range grants {
		if _, err := s.store.AddAuthorizationGrant(grant); err != nil {
			return err
		}
	}
	return nil
}
