package main

import (
	"net/http"
	"strings"
	"time"
)

type CreateAuthorizationRequest struct {
	ID              string     `json:"id"`
	UserID          string     `json:"userId"`
	SourceProjectID string     `json:"sourceProjectId"`
	TargetProjectID string     `json:"targetProjectId"`
	Purpose         string     `json:"purpose"`
	MemoryID        string     `json:"memoryId"`
	ConsentText     string     `json:"consentText"`
	Confirmed       bool       `json:"confirmed"`
	TTLHours        int        `json:"ttlHours"`
	ExpiresAt       *time.Time `json:"expiresAt"`
}

type AuthorizationResult struct {
	Authorization Authorization  `json:"authorization"`
	Snapshot      SnapshotRecord `json:"snapshot"`
	APIVersion    string         `json:"apiVersion"`
}

func (s *Service) CreateCrossProjectAuthorization(actor Actor, apiVersion string, req CreateAuthorizationRequest) (AuthorizationResult, error) {
	if err := RequirePermission(actor, PermissionCrossProjectGrant); err != nil {
		return AuthorizationResult{}, err
	}
	req.SourceProjectID = strings.TrimSpace(req.SourceProjectID)
	req.TargetProjectID = strings.TrimSpace(req.TargetProjectID)
	req.MemoryID = strings.TrimSpace(req.MemoryID)
	req.ConsentText = strings.TrimSpace(req.ConsentText)
	purpose, err := normalizePurpose(req.Purpose)
	if err != nil {
		return AuthorizationResult{}, err
	}
	if req.SourceProjectID == "" || req.TargetProjectID == "" {
		return AuthorizationResult{}, NewAPIError(http.StatusBadRequest, "project_required", "sourceProjectId and targetProjectId are required")
	}
	if req.SourceProjectID == req.TargetProjectID {
		return AuthorizationResult{}, NewAPIError(http.StatusBadRequest, "same_project", "cross-project authorization requires different source and target projects")
	}
	if !req.Confirmed || len(req.ConsentText) < 10 {
		return AuthorizationResult{}, NewAPIError(http.StatusBadRequest, "explicit_consent_required", "cross-project borrowing requires confirmed explicit consent text")
	}
	owner := strings.TrimSpace(req.UserID)
	if owner == "" {
		owner = actor.UserID
	}
	now := s.Now()
	var expiresAt *time.Time
	if req.ExpiresAt != nil {
		expires := req.ExpiresAt.UTC()
		expiresAt = &expires
	} else if req.TTLHours > 0 {
		expires := now.Add(time.Duration(req.TTLHours) * time.Hour)
		expiresAt = &expires
	} else {
		expires := now.Add(30 * 24 * time.Hour)
		expiresAt = &expires
	}
	if expiresAt.After(now) == false {
		return AuthorizationResult{}, NewAPIError(http.StatusBadRequest, "invalid_expiry", "authorization expiry must be in the future")
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.store.Data()
	sourceIndex := findProjectIndex(state, req.SourceProjectID)
	targetIndex := findProjectIndex(state, req.TargetProjectID)
	if sourceIndex < 0 || targetIndex < 0 {
		return AuthorizationResult{}, NewAPIError(http.StatusNotFound, "project_not_found", "source or target project does not exist")
	}
	if state.Projects[sourceIndex].Status == StatusProjectDeleted || state.Projects[targetIndex].Status == StatusProjectDeleted {
		return AuthorizationResult{}, NewAPIError(http.StatusConflict, ReasonProjectDeleted, "cannot authorize borrowing involving a deleted project")
	}
	if req.MemoryID != "" {
		memoryIndex := findMemoryIndex(state, req.MemoryID)
		if memoryIndex < 0 {
			return AuthorizationResult{}, NewAPIError(http.StatusNotFound, "memory_not_found", "authorized memory does not exist")
		}
		memory := state.Memories[memoryIndex]
		if memory.UserID != owner || memory.ProjectID != req.SourceProjectID || memory.Purpose != purpose {
			return AuthorizationResult{}, NewAPIError(http.StatusConflict, "scope_mismatch", "authorized memory is outside source project/purpose scope")
		}
		if memory.Status != StatusMemoryActive || !memory.Validity.ActiveAt(now) {
			return AuthorizationResult{}, NewAPIError(http.StatusConflict, "memory_not_active", "only active valid preferences can be authorized for borrowing")
		}
	}
	id := strings.TrimSpace(req.ID)
	if id != "" {
		if err := validateID(id, "authorization id"); err != nil {
			return AuthorizationResult{}, err
		}
		if findAuthorizationIndex(state, id) >= 0 {
			return AuthorizationResult{}, NewAPIError(http.StatusConflict, "authorization_exists", "authorization id already exists")
		}
	} else {
		id = s.store.NextID("auth")
	}
	auth := Authorization{
		ID: id, UserID: owner, Type: "cross_project_preference_borrow",
		SourceProjectID: req.SourceProjectID, TargetProjectID: req.TargetProjectID,
		Purpose: purpose, MemoryID: req.MemoryID, ConsentText: req.ConsentText,
		Confirmed: true, GrantedBy: actor.UserID, Status: StatusAuthorizationActive,
		CreatedAt: now, ExpiresAt: expiresAt,
	}
	state.Authorizations = append(state.Authorizations, auth)
	items := []any{map[string]any{"authorization": AuthorizationView(auth, actor, now)}}
	scope := map[string]any{"sourceProjectId": auth.SourceProjectID, "targetProjectId": auth.TargetProjectID, "purpose": purpose}
	snapshot, err := s.writeSnapshotLocked(actor, apiVersion, SnapshotKindAuthorization, scope, items, map[string]any{"action": "grant"})
	if err != nil {
		return AuthorizationResult{}, NewAPIError(http.StatusInternalServerError, "snapshot_write_failed", err.Error())
	}
	s.recordAuditLocked(actor, "cross-project-authorization.grant", "authorization", auth.ID, StatusAuthorizationActive, scope)
	if err := s.store.Persist(); err != nil {
		return AuthorizationResult{}, err
	}
	return AuthorizationResult{Authorization: auth, Snapshot: snapshot, APIVersion: apiVersion}, nil
}

func (s *Service) ListAuthorizations() []Authorization {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Authorization(nil), s.store.Data().Authorizations...)
}

func (s *Service) RevokeAuthorization(actor Actor, id, reason string, apiVersion string) (AuthorizationResult, error) {
	if err := RequirePermission(actor, PermissionCrossProjectGrant); err != nil {
		return AuthorizationResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.store.Data()
	index := findAuthorizationIndex(state, id)
	if index < 0 {
		return AuthorizationResult{}, NewAPIError(http.StatusNotFound, "authorization_not_found", "authorization does not exist", map[string]any{"authorizationId": id})
	}
	auth := state.Authorizations[index]
	if auth.Status != StatusAuthorizationActive {
		return AuthorizationResult{}, NewAPIError(http.StatusConflict, "authorization_inactive", "only active authorization can be revoked", map[string]any{"status": auth.Status})
	}
	now := s.Now()
	revokedAt := now
	auth.Status = StatusAuthorizationRevoked
	auth.RevokedAt = &revokedAt
	auth.RevokeReason = strings.TrimSpace(reason)
	if auth.RevokeReason == "" {
		auth.RevokeReason = "手动撤销跨项目借用授权"
	}
	state.Authorizations[index] = auth
	invalidated := 0
	for memoryIndex := range state.Memories {
		memory := &state.Memories[memoryIndex]
		if memory.BorrowAuthorizationID == auth.ID && memory.Status == StatusMemoryActive {
			memory.Status = StatusMemoryInvalid
			memory.InvalidatedAt = &now
			memory.InvalidReason = ReasonBorrowGrantRevoked
			memory.UpdatedAt = now
			invalidated++
		}
	}
	items := []any{map[string]any{"authorization": AuthorizationView(auth, actor, now), "invalidatedBorrowedMemories": invalidated}}
	snapshot, err := s.writeSnapshotLocked(actor, apiVersion, SnapshotKindAuthorization,
		map[string]any{"authorizationId": auth.ID, "sourceProjectId": auth.SourceProjectID, "targetProjectId": auth.TargetProjectID},
		items, map[string]any{"action": "revoke", "reason": auth.RevokeReason})
	if err != nil {
		return AuthorizationResult{}, NewAPIError(http.StatusInternalServerError, "snapshot_write_failed", err.Error())
	}
	s.recordAuditLocked(actor, "cross-project-authorization.revoke", "authorization", auth.ID, StatusAuthorizationRevoked, map[string]any{"invalidatedMemories": invalidated})
	if err := s.store.Persist(); err != nil {
		return AuthorizationResult{}, err
	}
	return AuthorizationResult{Authorization: auth, Snapshot: snapshot, APIVersion: apiVersion}, nil
}

type BorrowRequest struct {
	AuthorizationID string `json:"authorizationId"`
	TargetProjectID string `json:"targetProjectId"`
	Purpose         string `json:"purpose"`
}

type BorrowResult struct {
	Authorization Authorization  `json:"authorization"`
	Memories      []Memory       `json:"memories"`
	Snapshot      SnapshotRecord `json:"snapshot"`
	APIVersion    string         `json:"apiVersion"`
	Created       int            `json:"created"`
}

func (s *Service) BorrowPreferences(actor Actor, apiVersion string, req BorrowRequest) (BorrowResult, error) {
	if err := RequirePermission(actor, PermissionBorrowCreate); err != nil {
		return BorrowResult{}, err
	}
	req.AuthorizationID = strings.TrimSpace(req.AuthorizationID)
	if req.AuthorizationID == "" {
		return BorrowResult{}, NewAPIError(http.StatusBadRequest, "authorization_required", "authorizationId is required; cross-project borrowing needs separate consent")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	state := s.store.Data()
	authIndex := findAuthorizationIndex(state, req.AuthorizationID)
	if authIndex < 0 {
		s.recordFailureLocked(actor, "borrow.create", ReasonMissingAuthorization, "borrow rejected because authorization does not exist", http.StatusForbidden, map[string]any{"resourceType": "authorization", "resourceId": req.AuthorizationID})
		_ = s.store.Persist()
		return BorrowResult{}, NewAPIError(http.StatusForbidden, ReasonMissingAuthorization, "cross-project borrowing requires a separate active authorization")
	}
	auth := state.Authorizations[authIndex]
	now := s.Now()
	if !authorizationActive(auth, now) {
		code := ReasonAuthorizationInactive
		message := "cross-project authorization is revoked or expired"
		s.recordFailureLocked(actor, "borrow.create", code, message, http.StatusForbidden, map[string]any{"resourceType": "authorization", "resourceId": auth.ID, "authorizationStatus": auth.Status})
		_ = s.store.Persist()
		return BorrowResult{}, NewAPIError(http.StatusForbidden, code, message, map[string]any{"authorizationId": auth.ID, "status": auth.Status})
	}
	if actor.Role != RoleAdmin && auth.UserID != actor.UserID {
		return BorrowResult{}, NewAPIError(http.StatusForbidden, "authorization_owner_mismatch", "actor does not own this cross-project authorization")
	}
	if strings.TrimSpace(req.TargetProjectID) != "" && req.TargetProjectID != auth.TargetProjectID {
		return BorrowResult{}, NewAPIError(http.StatusConflict, "scope_mismatch", "target project does not match authorization")
	}
	if strings.TrimSpace(req.Purpose) != "" && req.Purpose != auth.Purpose {
		return BorrowResult{}, NewAPIError(http.StatusConflict, "scope_mismatch", "purpose does not match authorization")
	}
	targetIndex := findProjectIndex(state, auth.TargetProjectID)
	sourceIndex := findProjectIndex(state, auth.SourceProjectID)
	if targetIndex < 0 || sourceIndex < 0 || state.Projects[targetIndex].Status == StatusProjectDeleted || state.Projects[sourceIndex].Status == StatusProjectDeleted {
		return BorrowResult{}, NewAPIError(http.StatusConflict, ReasonProjectDeleted, "cannot borrow from or into a deleted project")
	}

	var sources []Memory
	if auth.MemoryID != "" {
		memoryIndex := findMemoryIndex(state, auth.MemoryID)
		if memoryIndex < 0 {
			return BorrowResult{}, NewAPIError(http.StatusNotFound, "memory_not_found", "authorized memory does not exist")
		}
		source := state.Memories[memoryIndex]
		if source.UserID != auth.UserID || source.ProjectID != auth.SourceProjectID || source.Purpose != auth.Purpose {
			return BorrowResult{}, NewAPIError(http.StatusConflict, "scope_mismatch", "authorized memory no longer matches grant scope")
		}
		sources = append(sources, source)
	} else {
		for _, memory := range state.Memories {
			if memory.UserID == auth.UserID && memory.ProjectID == auth.SourceProjectID && memory.Purpose == auth.Purpose && memory.Status == StatusMemoryActive && memory.Validity.ActiveAt(now) {
				sources = append(sources, memory)
			}
		}
	}
	if len(sources) == 0 {
		s.recordFailureLocked(actor, "borrow.create", "no_borrowable_preferences", "authorization has no active valid source preferences", http.StatusConflict, map[string]any{"authorizationId": auth.ID})
		_ = s.store.Persist()
		return BorrowResult{}, NewAPIError(http.StatusConflict, "no_borrowable_preferences", "no active valid preference matches the authorization scope")
	}

	var borrowed []Memory
	created := 0
	for _, source := range sources {
		existingIndex := -1
		for memoryIndex := range state.Memories {
			memory := state.Memories[memoryIndex]
			if memory.BorrowAuthorizationID == auth.ID && memory.BorrowedFromMemoryID == source.ID {
				existingIndex = memoryIndex
				break
			}
		}
		if existingIndex >= 0 {
			borrowed = append(borrowed, state.Memories[existingIndex])
			continue
		}
		until := source.Validity.ValidUntil
		if auth.ExpiresAt != nil && (until == nil || auth.ExpiresAt.Before(*until)) {
			expiry := *auth.ExpiresAt
			until = &expiry
		}
		memoryID := s.store.NextID("mem")
		memory := Memory{
			ID: memoryID, UserID: auth.UserID, ProjectID: auth.TargetProjectID,
			Purpose: auth.Purpose, Key: source.Key, Value: source.Value,
			Status: StatusMemoryActive, Version: source.Version,
			Validity: TimeRange{ValidFrom: source.Validity.ValidFrom, ValidUntil: until},
			Source: Source{
				Kind: "cross_project_borrow", Label: "经单独授权借用：" + source.Source.Label,
				Reference: "authorization://" + auth.ID + "/memory/" + source.ID,
				Version:   source.Source.Version, Excerpt: source.Source.Excerpt,
				Confidence: source.Source.Confidence,
			},
			CandidateID:           source.CandidateID,
			OriginProjectID:       auth.SourceProjectID,
			BorrowAuthorizationID: auth.ID,
			BorrowedFromMemoryID:  source.ID,
			CreatedAt:             now, UpdatedAt: now,
		}
		state.Memories = append(state.Memories, memory)
		borrowed = append(borrowed, memory)
		created++
	}
	items := make([]any, 0, len(borrowed)+1)
	items = append(items, map[string]any{"authorization": AuthorizationView(auth, actor, now)})
	for _, memory := range borrowed {
		items = append(items, map[string]any{"memory": MemoryView(memory, actor, now)})
	}
	scope := map[string]any{"authorizationId": auth.ID, "sourceProjectId": auth.SourceProjectID, "targetProjectId": auth.TargetProjectID, "purpose": auth.Purpose}
	snapshot, err := s.writeSnapshotLocked(actor, apiVersion, SnapshotKindBorrow, scope, items, map[string]any{"created": created, "sourceCount": len(sources)})
	if err != nil {
		return BorrowResult{}, NewAPIError(http.StatusInternalServerError, "snapshot_write_failed", err.Error())
	}
	s.recordAuditLocked(actor, "borrow.create", "authorization", auth.ID, StatusMemoryActive, map[string]any{"created": created, "targetProjectId": auth.TargetProjectID})
	if err := s.store.Persist(); err != nil {
		return BorrowResult{}, err
	}
	return BorrowResult{Authorization: auth, Memories: borrowed, Snapshot: snapshot, APIVersion: apiVersion, Created: created}, nil
}
