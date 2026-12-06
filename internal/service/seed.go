package service

import (
	"time"

	"handoff-gateway/internal/domain"
)

// Deterministic seed identifiers make the local mock and tests readable.
const (
	SeedTaskPrimary = "task-handoff-demo"
	SeedTaskFailure = "task-failure-demo"

	SeedAgentOld       = "agent-orion-old"
	SeedAgentNew       = "agent-nova-new"
	SeedAgentRogue     = "agent-rogue"
	SeedAgentFailOld   = "agent-fail-old"
	SeedAgentFailNew   = "agent-fail-new"
	SeedManager        = "manager-lin"
	SeedAuditor        = "auditor-zhao"
	SeedSecurity       = "security-chen"
	SeedAdmin          = "admin-root"
	SeedPrimaryRunID   = "run-seed-primary"
	SeedFailureRunID   = "run-seed-failure"
	SeedOldLeaseID     = "lease-old-primary"
	SeedFailOldLeaseID = "lease-old-failure"
)

// SeedMockData installs deterministic agents, memories, old grants, and leases.
// It is idempotent because Meta.Seeded is persisted after the first seed.
func (s *Service) SeedMockData() error {
	return s.store.Update(func(d *domain.Data) error {
		if d.Meta.Seeded {
			return nil
		}
		now := s.Now()
		d.Meta.SchemaVersion = domain.SchemaVersion
		d.Meta.RunSequence = 2
		d.Meta.Seeded = true

		d.Agents = append(d.Agents,
			domain.Agent{ID: SeedAgentOld, Name: "Orion (old executor)", Role: domain.RoleAgent,
				Capabilities: []string{"memory:recall", "task:" + SeedTaskPrimary}, Status: "active", CreatedAt: now.Add(-2 * time.Hour)},
			domain.Agent{ID: SeedAgentNew, Name: "Nova (new executor)", Role: domain.RoleAgent,
				Capabilities: []string{"memory:recall", "task:" + SeedTaskPrimary}, Status: "active", CreatedAt: now.Add(-2 * time.Hour)},
			domain.Agent{ID: SeedAgentRogue, Name: "Rogue (unregistered mock)", Role: domain.RoleAgent,
				Capabilities: []string{"memory:recall"}, Status: "active", CreatedAt: now.Add(-time.Hour)},
			domain.Agent{ID: SeedAgentFailOld, Name: "Failure-task old agent", Role: domain.RoleAgent,
				Capabilities: []string{"memory:recall", "task:" + SeedTaskFailure}, Status: "active", CreatedAt: now.Add(-2 * time.Hour)},
			domain.Agent{ID: SeedAgentFailNew, Name: "Failure-task new agent", Role: domain.RoleAgent,
				Capabilities: []string{"memory:recall", "task:" + SeedTaskFailure}, Status: "active", CreatedAt: now.Add(-2 * time.Hour)},
			domain.Agent{ID: SeedManager, Name: "Lin (handoff manager)", Role: domain.RoleManager,
				Capabilities: []string{"checklist:confirm"}, Status: "active", CreatedAt: now.Add(-3 * time.Hour)},
			domain.Agent{ID: SeedAuditor, Name: "Zhao (auditor)", Role: domain.RoleAuditor,
				Capabilities: []string{"audit:read"}, Status: "active", CreatedAt: now.Add(-3 * time.Hour)},
			domain.Agent{ID: SeedSecurity, Name: "Chen (security)", Role: domain.RoleSecurity,
				Capabilities: []string{"security:revoke"}, Status: "active", CreatedAt: now.Add(-3 * time.Hour)},
			domain.Agent{ID: SeedAdmin, Name: "Root administrator", Role: domain.RoleAdmin,
				Capabilities: []string{"*"}, Status: "active", CreatedAt: now.Add(-3 * time.Hour)},
		)

		primarySource := func(ref string, author string, captured time.Time, version string) domain.Source {
			return domain.Source{Type: "mock", Ref: ref, Author: author, Version: version, CapturedAt: captured}
		}
		d.Memories = append(d.Memories,
			domain.Memory{ID: "mem-brief", TaskID: SeedTaskPrimary, OwnerAgentID: SeedAgentOld,
				Title: "任务交接简报", Summary: "本次委派的目标、范围和当前运行编号。",
				Content:        "Primary handoff run must preserve run number and hash-chained snapshots.",
				Classification: domain.ClassificationNormal, Scopes: []string{"memory:recall", "task:" + SeedTaskPrimary},
				Source:  primarySource("mock://conversation/task-handoff-demo/messages/msg-brief", "user-1", now.Add(-2*time.Hour), "v1"),
				Version: 1, Status: domain.MemoryActive, RetentionExpiresAt: now.Add(24 * time.Hour), CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now.Add(-2 * time.Hour)},
			domain.Memory{ID: "mem-contract", TaskID: SeedTaskPrimary, OwnerAgentID: SeedAgentOld,
				Title: "裁剪后的交接 API 契约", Summary: "逐项确认接口、召回请求和错误码。",
				Content:        "Only confirmed checklist items become active grants after handoff activation.",
				Classification: domain.ClassificationInternal, Scopes: []string{"memory:recall", "task:" + SeedTaskPrimary},
				Source:  primarySource("mock://files/handoff-api.md#checklist", SeedAgentOld, now.Add(-90*time.Minute), "v3"),
				Version: 3, Status: domain.MemoryActive, RetentionExpiresAt: now.Add(2 * time.Hour), CreatedAt: now.Add(-90 * time.Minute), UpdatedAt: now.Add(-10 * time.Minute)},
			domain.Memory{ID: "mem-decision", TaskID: SeedTaskPrimary, OwnerAgentID: SeedAgentOld,
				Title: "逐项确认决策记录", Summary: "经理对每条记忆的确认人、备注和来源。",
				Content:        "Item confirmation creates a non-active authorization record until activation.",
				Classification: domain.ClassificationNormal, Scopes: []string{"memory:recall", "task:" + SeedTaskPrimary},
				Source:  primarySource("mock://meetings/2026-12-07/handoff/decisions", SeedManager, now.Add(-45*time.Minute), "v2"),
				Version: 2, Status: domain.MemoryActive, RetentionExpiresAt: now.Add(90 * time.Minute), CreatedAt: now.Add(-45 * time.Minute), UpdatedAt: now.Add(-5 * time.Minute)},
			domain.Memory{ID: "mem-run-policy", TaskID: SeedTaskPrimary, OwnerAgentID: SeedAgentOld,
				Title: "运行编号与历史快照规则", Summary: "运行编号单调递增，快照哈希链必须可核对。",
				Content:        "Reconcile verifies run numbers, references, snapshot hashes, and terminal revocation.",
				Classification: domain.ClassificationInternal, Scopes: []string{"memory:recall", "task:" + SeedTaskPrimary},
				Source:  primarySource("mock://system/run-snapshot-policy", "policy-bot", now.Add(-30*time.Minute), "v1"),
				Version: 1, Status: domain.MemoryActive, RetentionExpiresAt: now.Add(6 * time.Hour), CreatedAt: now.Add(-30 * time.Minute), UpdatedAt: now.Add(-30 * time.Minute)},
			domain.Memory{ID: "mem-other-task", TaskID: "task-other", OwnerAgentID: SeedAgentOld,
				Title: "其他任务记忆", Summary: "不属于本次交接任务，必须被裁剪。",
				Classification: domain.ClassificationNormal, Scopes: []string{"memory:recall", "task:task-other"},
				Source:  primarySource("mock://conversation/task-other/messages/1", "user-2", now.Add(-2*time.Hour), "v1"),
				Version: 1, Status: domain.MemoryActive, RetentionExpiresAt: now.Add(24 * time.Hour), CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now.Add(-2 * time.Hour)},
			domain.Memory{ID: "mem-expired", TaskID: SeedTaskPrimary, OwnerAgentID: SeedAgentOld,
				Title: "超过保留期限的记忆", Summary: "预览时必须因 memory_expired 被排除。",
				Classification: domain.ClassificationNormal, Scopes: []string{"memory:recall", "task:" + SeedTaskPrimary},
				Source:  primarySource("mock://archive/expired-note", "archive-bot", now.Add(-48*time.Hour), "v1"),
				Version: 1, Status: domain.MemoryActive, RetentionExpiresAt: now.Add(-time.Hour), CreatedAt: now.Add(-48 * time.Hour), UpdatedAt: now.Add(-48 * time.Hour)},
			domain.Memory{ID: "mem-revoked", TaskID: SeedTaskPrimary, OwnerAgentID: SeedAgentOld,
				Title: "已撤回记忆", Summary: "状态为 revoked，不能进入新交接清单。",
				Classification: domain.ClassificationInternal, Scopes: []string{"memory:recall", "task:" + SeedTaskPrimary},
				Source:  primarySource("mock://conversation/revoked-note", "user-1", now.Add(-3*time.Hour), "v1"),
				Version: 1, Status: domain.MemoryRevoked, RetentionExpiresAt: now.Add(24 * time.Hour), CreatedAt: now.Add(-3 * time.Hour), UpdatedAt: now.Add(-time.Hour)},
			domain.Memory{ID: "mem-restricted-secret", TaskID: SeedTaskPrimary, OwnerAgentID: SeedSecurity,
				Title: "受限凭据片段", Summary: "新执行者没有 restricted 能力，默认不得列入清单。",
				Content:        "LOCAL-MOCK-SECRET-ONLY",
				Classification: domain.ClassificationRestricted, Scopes: []string{"security:restricted"},
				Source:  primarySource("mock://vault/secret-rotation-2026-12-07", SeedSecurity, now.Add(-20*time.Minute), "v9"),
				Version: 9, Status: domain.MemoryActive, RetentionExpiresAt: now.Add(12 * time.Hour), CreatedAt: now.Add(-20 * time.Minute), UpdatedAt: now.Add(-20 * time.Minute)},
			domain.Memory{ID: "mem-fail-brief", TaskID: SeedTaskFailure, OwnerAgentID: SeedAgentFailOld,
				Title: "失败演练交接事实", Summary: "用于验证交接失败不会扩大授权。",
				Classification: domain.ClassificationNormal, Scopes: []string{"memory:recall", "task:" + SeedTaskFailure},
				Source:  primarySource("mock://conversation/task-failure-demo/messages/1", "user-3", now.Add(-2*time.Hour), "v1"),
				Version: 1, Status: domain.MemoryActive, RetentionExpiresAt: now.Add(2 * time.Hour), CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now.Add(-2 * time.Hour)},
			domain.Memory{ID: "mem-fail-contract", TaskID: SeedTaskFailure, OwnerAgentID: SeedAgentFailOld,
				Title: "失败演练接口约定", Summary: "失败分支中逐项确认后仍不得激活。",
				Classification: domain.ClassificationInternal, Scopes: []string{"memory:recall", "task:" + SeedTaskFailure},
				Source:  primarySource("mock://files/failure-handoff.md", SeedAgentFailOld, now.Add(-time.Hour), "v1"),
				Version: 1, Status: domain.MemoryActive, RetentionExpiresAt: now.Add(2 * time.Hour), CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour)},
		)

		d.Runs = append(d.Runs,
			domain.Run{ID: SeedPrimaryRunID, Number: 1, TaskID: SeedTaskPrimary, SourceAgentID: SeedAgentOld,
				TargetAgentID: SeedAgentOld, Status: "running", CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now.Add(-time.Minute)},
			domain.Run{ID: SeedFailureRunID, Number: 2, TaskID: SeedTaskFailure, SourceAgentID: SeedAgentFailOld,
				TargetAgentID: SeedAgentFailOld, Status: "running", CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now.Add(-time.Minute)},
		)

		primaryLeaseExpiry := now.Add(time.Hour)
		d.Leases = append(d.Leases,
			domain.Lease{ID: SeedOldLeaseID, RunID: SeedPrimaryRunID, RunNumber: 1, TaskID: SeedTaskPrimary,
				AgentID: SeedAgentOld, Resource: "memory-recall", Scopes: []string{"memory:recall", "task:" + SeedTaskPrimary},
				Status: domain.LeaseActive, Source: domain.Source{Type: "task_lease", Ref: "mock://leases/primary-original", Author: "coordinator-1", CapturedAt: now.Add(-2 * time.Hour)},
				IssuedAt: now.Add(-2 * time.Hour), ExpiresAt: primaryLeaseExpiry},
			domain.Lease{ID: SeedFailOldLeaseID, RunID: SeedFailureRunID, RunNumber: 2, TaskID: SeedTaskFailure,
				AgentID: SeedAgentFailOld, Resource: "memory-recall", Scopes: []string{"memory:recall", "task:" + SeedTaskFailure},
				Status: domain.LeaseActive, Source: domain.Source{Type: "task_lease", Ref: "mock://leases/failure-original", Author: "coordinator-2", CapturedAt: now.Add(-2 * time.Hour)},
				IssuedAt: now.Add(-2 * time.Hour), ExpiresAt: now.Add(2 * time.Hour)},
		)

		oldGrant := func(id, memoryID string, version int, expires time.Time) domain.Grant {
			return domain.Grant{ID: id, HandoffID: "", RunID: SeedPrimaryRunID, RunNumber: 1, TaskID: SeedTaskPrimary,
				AgentID: SeedAgentOld, MemoryID: memoryID, MemoryVersion: version, Scopes: []string{"memory:recall"},
				Access: "recall", Status: domain.GrantActive,
				Source:       domain.Source{Type: "authorization", Ref: "mock://authorizations/primary-original", Author: "coordinator-1", Version: "v1", CapturedAt: now.Add(-2 * time.Hour)},
				MemorySource: mustMemorySource(d.Memories, memoryID), LeaseID: SeedOldLeaseID,
				CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now.Add(-2 * time.Hour),
				ConfirmedAt: &[]time.Time{now.Add(-2 * time.Hour)}[0], GrantedAt: &[]time.Time{now.Add(-2 * time.Hour)}[0],
				ExpiresAt: expires}
		}
		d.Grants = append(d.Grants,
			oldGrant("grant-old-brief", "mem-brief", 1, primaryLeaseExpiry),
			oldGrant("grant-old-contract", "mem-contract", 3, primaryLeaseExpiry),
			oldGrant("grant-old-decision", "mem-decision", 2, primaryLeaseExpiry),
			oldGrant("grant-old-run-policy", "mem-run-policy", 1, primaryLeaseExpiry),
			domain.Grant{ID: "grant-fail-old-brief", RunID: SeedFailureRunID, RunNumber: 2, TaskID: SeedTaskFailure,
				AgentID: SeedAgentFailOld, MemoryID: "mem-fail-brief", MemoryVersion: 1, Scopes: []string{"memory:recall"},
				Access: "recall", Status: domain.GrantActive,
				Source:       domain.Source{Type: "authorization", Ref: "mock://authorizations/failure-original", Author: "coordinator-2", CapturedAt: now.Add(-2 * time.Hour)},
				MemorySource: mustMemorySource(d.Memories, "mem-fail-brief"), LeaseID: SeedFailOldLeaseID,
				CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now.Add(-2 * time.Hour),
				ConfirmedAt: &[]time.Time{now.Add(-2 * time.Hour)}[0], GrantedAt: &[]time.Time{now.Add(-2 * time.Hour)}[0],
				ExpiresAt: now.Add(2 * time.Hour)},
			domain.Grant{ID: "grant-fail-old-contract", RunID: SeedFailureRunID, RunNumber: 2, TaskID: SeedTaskFailure,
				AgentID: SeedAgentFailOld, MemoryID: "mem-fail-contract", MemoryVersion: 1, Scopes: []string{"memory:recall"},
				Access: "recall", Status: domain.GrantActive,
				Source:       domain.Source{Type: "authorization", Ref: "mock://authorizations/failure-original", Author: "coordinator-2", CapturedAt: now.Add(-2 * time.Hour)},
				MemorySource: mustMemorySource(d.Memories, "mem-fail-contract"), LeaseID: SeedFailOldLeaseID,
				CreatedAt: now.Add(-2 * time.Hour), UpdatedAt: now.Add(-2 * time.Hour),
				ConfirmedAt: &[]time.Time{now.Add(-2 * time.Hour)}[0], GrantedAt: &[]time.Time{now.Add(-2 * time.Hour)}[0],
				ExpiresAt: now.Add(2 * time.Hour)},
		)

		appendEvent(d, now, domain.Actor{ID: SeedAdmin, Role: domain.RoleAdmin}, "seed.mock_loaded", 0, "", "store", "allow",
			"deterministic local mock data loaded", map[string]any{"memories": len(d.Memories), "agents": len(d.Agents)})
		return nil
	})
}

func mustMemorySource(memories []domain.Memory, id string) domain.Source {
	for _, m := range memories {
		if m.ID == id {
			return m.Source
		}
	}
	return domain.Source{Type: "unknown", Ref: id}
}
