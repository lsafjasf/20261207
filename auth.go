package main

import (
	"net/http"
	"sort"
	"strings"
	"time"
)

var tokenActors = map[string]struct {
	UserID string
	Role   string
}{
	"token-viewer":   {UserID: MockUserID, Role: RoleViewer},
	"token-editor":   {UserID: MockUserID, Role: RoleEditor},
	"token-reviewer": {UserID: MockUserID, Role: RoleReviewer},
	"token-admin":    {UserID: MockUserID, Role: RoleAdmin},
}

func permissionsForRole(role string) []string {
	set := rolePermissions[role]
	permissions := make([]string, 0, len(set))
	for permission := range set {
		permissions = append(permissions, permission)
	}
	sort.Strings(permissions)
	return permissions
}

func ActorFromRequest(r *http.Request) Actor {
	role := strings.TrimSpace(r.Header.Get("X-Role"))
	userID := strings.TrimSpace(firstNonEmpty(r.Header.Get("X-User-Id"), r.Header.Get("X-Actor-Id")))

	token := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
	if token != "" {
		if mapped, ok := tokenActors[token]; ok {
			if role == "" {
				role = mapped.Role
			}
			if userID == "" {
				userID = mapped.UserID
			}
		} else if strings.Contains(token, ":") {
			parts := strings.SplitN(token, ":", 2)
			if role == "" && rolePermissions[parts[1]] != nil {
				role = parts[1]
			}
			if userID == "" {
				userID = parts[0]
			}
		}
	}

	if role == "" {
		role = RoleViewer
	}
	if rolePermissions[role] == nil {
		role = RoleViewer
	}
	if userID == "" {
		userID = MockUserID
	}
	return Actor{UserID: userID, Role: role, Permissions: permissionsForRole(role)}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func RequirePermission(actor Actor, permission string) error {
	if !actor.Can(permission) {
		return ErrorWithDetails(http.StatusForbidden, "permission_denied",
			"current role cannot perform this action",
			map[string]any{"role": actor.Role, "requiredPermission": permission})
	}
	return nil
}

func ProjectView(project Project, actor Actor) map[string]any {
	return map[string]any{
		"id":            project.ID,
		"userId":        project.UserID,
		"name":          project.Name,
		"status":        project.Status,
		"createdAt":     project.CreatedAt,
		"deletedAt":     project.DeletedAt,
		"deleteReason":  project.DeleteReason,
		"sourceVisible": actor.Can(PermissionSourceDetail),
	}
}

func SourceView(source Source, actor Actor) map[string]any {
	view := map[string]any{
		"kind":  source.Kind,
		"label": source.Label,
	}
	if actor.Can(PermissionSourceDetail) {
		view["reference"] = source.Reference
		view["version"] = source.Version
		view["excerpt"] = source.Excerpt
		view["confidence"] = source.Confidence
	} else {
		view["redacted"] = true
	}
	return view
}

func effectiveCandidateStatus(candidate Candidate, now time.Time) string {
	if candidate.InvalidReason != "" || candidate.Status == StatusInvalid {
		return StatusInvalid
	}
	if candidate.Status == StatusPending && !candidate.Validity.ActiveAt(now) {
		return StatusExpired
	}
	return candidate.Status
}

func CandidateView(candidate Candidate, actor Actor, now time.Time) map[string]any {
	view := map[string]any{
		"id":               candidate.ID,
		"userId":           candidate.UserID,
		"projectId":        candidate.ProjectID,
		"purpose":          candidate.Purpose,
		"key":              candidate.Key,
		"value":            candidate.Value,
		"title":            candidate.Title,
		"status":           candidate.Status,
		"effectiveStatus":  effectiveCandidateStatus(candidate, now),
		"validity":         candidate.Validity,
		"source":           SourceView(candidate.Source, actor),
		"confidence":       candidate.Confidence,
		"createdAt":        candidate.CreatedAt,
		"updatedAt":        candidate.UpdatedAt,
		"decidedAt":        candidate.DecidedAt,
		"decisionActorId":  candidate.DecisionActorID,
		"rejectionReason":  candidate.RejectionReason,
		"mergedMemoryId":   candidate.MergedMemoryID,
		"invalidatedAt":    candidate.InvalidatedAt,
		"invalidReason":    candidate.InvalidReason,
		"previousStatus":   candidate.PreviousStatus,
		"interfaceVersion": "v1",
	}
	return view
}

func MemoryView(memory Memory, actor Actor, now time.Time) map[string]any {
	effective := memory.Status
	if memory.Status == StatusActive && !memory.Validity.ActiveAt(now) {
		effective = StatusExpired
	}
	view := map[string]any{
		"id":                    memory.ID,
		"userId":                memory.UserID,
		"projectId":             memory.ProjectID,
		"purpose":               memory.Purpose,
		"key":                   memory.Key,
		"value":                 memory.Value,
		"status":                memory.Status,
		"effectiveStatus":       effective,
		"version":               memory.Version,
		"validity":              memory.Validity,
		"source":                SourceView(memory.Source, actor),
		"candidateId":           memory.CandidateID,
		"previousMemoryId":      memory.PreviousMemoryID,
		"supersededByMemoryId":  memory.SupersededByMemoryID,
		"originProjectId":       memory.OriginProjectID,
		"borrowAuthorizationId": memory.BorrowAuthorizationID,
		"borrowedFromMemoryId":  memory.BorrowedFromMemoryID,
		"createdAt":             memory.CreatedAt,
		"updatedAt":             memory.UpdatedAt,
		"invalidatedAt":         memory.InvalidatedAt,
		"invalidReason":         memory.InvalidReason,
		"interfaceVersion":      "v1",
	}
	return view
}

func AuthorizationView(auth Authorization, actor Actor, now time.Time) map[string]any {
	status := auth.Status
	if status == StatusAuthorizationActive && auth.ExpiresAt != nil && now.After(*auth.ExpiresAt) {
		status = StatusAuthorizationExpired
	}
	return map[string]any{
		"id":              auth.ID,
		"userId":          auth.UserID,
		"type":            auth.Type,
		"sourceProjectId": auth.SourceProjectID,
		"targetProjectId": auth.TargetProjectID,
		"purpose":         auth.Purpose,
		"memoryId":        auth.MemoryID,
		"consentText":     auth.ConsentText,
		"confirmed":       auth.Confirmed,
		"grantedBy":       auth.GrantedBy,
		"status":          auth.Status,
		"effectiveStatus": status,
		"createdAt":       auth.CreatedAt,
		"expiresAt":       auth.ExpiresAt,
		"revokedAt":       auth.RevokedAt,
		"revokeReason":    auth.RevokeReason,
	}
}
