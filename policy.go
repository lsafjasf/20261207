package memoryexport

import (
	"fmt"
	"slices"
	"strings"
)

type roleCapability struct {
	resources []ResourceKind
	scopes    []Scope
}

var roleCapabilities = map[Role]roleCapability{
	RoleOwner: {
		resources: []ResourceKind{ResourceMemories, ResourceValidationRuns, ResourceTombstones, ResourceAuthorizations},
		scopes:    []Scope{ScopePrivate, ScopeTeam, ScopeTenant},
	},
	RoleAdmin: {
		resources: []ResourceKind{ResourceMemories, ResourceValidationRuns, ResourceTombstones, ResourceAuthorizations},
		scopes:    []Scope{ScopePrivate, ScopeTeam, ScopeTenant},
	},
	RoleMember: {
		resources: []ResourceKind{ResourceMemories},
		scopes:    []Scope{ScopePrivate, ScopeTeam},
	},
	RoleViewer: {
		resources: []ResourceKind{ResourceMemories},
		scopes:    []Scope{ScopePrivate},
	},
	RoleAuditor: {
		resources: []ResourceKind{ResourceValidationRuns, ResourceTombstones, ResourceAuthorizations},
		scopes:    []Scope{ScopePrivate, ScopeTeam, ScopeTenant},
	},
}

var allResources = []ResourceKind{
	ResourceMemories,
	ResourceValidationRuns,
	ResourceTombstones,
	ResourceAuthorizations,
}

func validateIdentity(tenantID, actorID string, role Role) error {
	if strings.TrimSpace(tenantID) == "" {
		return &APIError{Code: "tenant_required", Message: "tenant_id is required", Status: 400}
	}
	if strings.TrimSpace(actorID) == "" {
		return &APIError{Code: "actor_required", Message: "actor_id is required", Status: 400}
	}
	if _, ok := roleCapabilities[role]; !ok {
		return &APIError{Code: "role_not_allowed", Message: fmt.Sprintf("role %q is not recognized", role), Status: 403}
	}
	return nil
}

func validatePurpose(purpose string) error {
	if strings.TrimSpace(purpose) == "" {
		return &APIError{Code: "purpose_required", Message: "purpose is required", Status: 400}
	}
	if len(purpose) > 64 {
		return &APIError{Code: "purpose_too_long", Message: "purpose must be at most 64 bytes", Status: 400}
	}
	for _, r := range purpose {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '-', r == '_', r == '.', r == ':':
		default:
			return &APIError{Code: "purpose_invalid", Message: "purpose may contain lowercase letters, digits, '-', '_', '.' and ':'", Status: 400}
		}
	}
	return nil
}

func resolveExportPolicy(role Role, requestedResources []ResourceKind, requestedScopes []Scope) ([]ResourceKind, []Scope, error) {
	capability, ok := roleCapabilities[role]
	if !ok {
		return nil, nil, &APIError{Code: "role_not_allowed", Message: "role is not recognized", Status: 403}
	}

	resources := requestedResources
	if len(resources) == 0 {
		resources = capability.resources
	}
	var allowedResources []ResourceKind
	for _, resource := range resources {
		if !validResource(resource) {
			return nil, nil, &APIError{Code: "resource_invalid", Message: fmt.Sprintf("unknown resource %q", resource), Status: 400}
		}
		if slices.Contains(capability.resources, resource) && !slices.Contains(allowedResources, resource) {
			allowedResources = append(allowedResources, resource)
		}
	}

	scopes := requestedScopes
	if len(scopes) == 0 {
		scopes = capability.scopes
	}
	var allowedScopes []Scope
	for _, scope := range scopes {
		if !validScope(scope) {
			return nil, nil, &APIError{Code: "scope_invalid", Message: fmt.Sprintf("unknown memory scope %q", scope), Status: 400}
		}
		if slices.Contains(capability.scopes, scope) && !slices.Contains(allowedScopes, scope) {
			allowedScopes = append(allowedScopes, scope)
		}
	}

	if len(allowedResources) == 0 {
		return nil, nil, &APIError{
			Code:    "export_scope_forbidden",
			Message: "role cannot export any requested resource",
			Status:  403,
		}
	}
	return allowedResources, allowedScopes, nil
}

func validResource(resource ResourceKind) bool {
	return slices.Contains(allResources, resource)
}

func validScope(scope Scope) bool {
	return scope == ScopePrivate || scope == ScopeTeam || scope == ScopeTenant
}

func canReadMemory(role Role, actorID string, memory *Memory, allowedScopes []Scope) bool {
	if !slices.Contains(allowedScopes, memory.Scope) {
		return false
	}
	switch role {
	case RoleOwner, RoleAdmin:
		return true
	case RoleMember:
		if memory.Scope == ScopeTeam {
			return true
		}
		return memory.Scope == ScopePrivate && memory.OwnerID == actorID
	case RoleViewer:
		return memory.Scope == ScopePrivate && memory.OwnerID == actorID
	default:
		return false
	}
}

func canImport(role Role) bool {
	return role == RoleOwner || role == RoleAdmin
}

func allowedImportResources(role Role, requested []ResourceKind) ([]ResourceKind, error) {
	capability, ok := roleCapabilities[role]
	if !ok {
		return nil, &APIError{Code: "role_not_allowed", Message: "role is not recognized", Status: 403}
	}
	if !canImport(role) {
		return nil, &APIError{Code: "import_forbidden", Message: "only owner and admin roles may import packages", Status: 403}
	}
	if len(requested) == 0 {
		return capability.resources, nil
	}
	var allowed []ResourceKind
	for _, resource := range requested {
		if !validResource(resource) {
			return nil, &APIError{Code: "resource_invalid", Message: fmt.Sprintf("unknown resource %q", resource), Status: 400}
		}
		if slices.Contains(capability.resources, resource) && !slices.Contains(allowed, resource) {
			allowed = append(allowed, resource)
		}
	}
	if len(allowed) == 0 {
		return nil, &APIError{Code: "import_scope_forbidden", Message: "no requested resource is permitted for this role", Status: 403}
	}
	return allowed, nil
}

func allowedImportScopes(role Role, requested []Scope) ([]Scope, error) {
	capability, ok := roleCapabilities[role]
	if !ok {
		return nil, &APIError{Code: "role_not_allowed", Message: "role is not recognized", Status: 403}
	}
	if len(requested) == 0 {
		return capability.scopes, nil
	}
	var allowed []Scope
	for _, scope := range requested {
		if !validScope(scope) {
			return nil, &APIError{Code: "scope_invalid", Message: fmt.Sprintf("unknown memory scope %q", scope), Status: 400}
		}
		if slices.Contains(capability.scopes, scope) && !slices.Contains(allowed, scope) {
			allowed = append(allowed, scope)
		}
	}
	return allowed, nil
}
