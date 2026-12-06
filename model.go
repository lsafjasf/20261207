package main

import (
	"encoding/json"
	"time"
)

const (
	ServiceName    = "prefgate"
	CurrentAPIVers = "v2"
)

const (
	RoleViewer   = "viewer"
	RoleEditor   = "editor"
	RoleReviewer = "reviewer"
	RoleAdmin    = "admin"
)

const (
	PermissionProjectRead       = "project:read"
	PermissionProjectCreate     = "project:create"
	PermissionProjectDelete     = "project:delete"
	PermissionCandidateRead     = "candidate:read"
	PermissionCandidateWrite    = "candidate:write"
	PermissionCandidateMerge    = "candidate:merge"
	PermissionCandidateReject   = "candidate:reject"
	PermissionMemoryRead        = "memory:read"
	PermissionSessionCreate     = "session:create"
	PermissionSessionRead       = "session:read"
	PermissionSnapshotReference = "snapshot:reference"
	PermissionSnapshotRead      = "snapshot:read"
	PermissionCrossProjectGrant = "cross-project:grant"
	PermissionBorrowCreate      = "borrow:create"
	PermissionFailureRead       = "failure:read"
	PermissionAuditRead         = "audit:read"
	PermissionMockSeed          = "mock:seed"
	PermissionSourceDetail      = "source:detail"
)

var rolePermissions = map[string]map[string]bool{
	RoleViewer: {
		PermissionProjectRead:       true,
		PermissionCandidateRead:     true,
		PermissionMemoryRead:        true,
		PermissionSessionCreate:     true,
		PermissionSessionRead:       true,
		PermissionSnapshotReference: true,
		PermissionSnapshotRead:      true,
	},
	RoleEditor: {
		PermissionProjectRead:       true,
		PermissionProjectCreate:     true,
		PermissionCandidateRead:     true,
		PermissionCandidateWrite:    true,
		PermissionCandidateMerge:    true,
		PermissionCandidateReject:   true,
		PermissionMemoryRead:        true,
		PermissionSessionCreate:     true,
		PermissionSessionRead:       true,
		PermissionSnapshotReference: true,
		PermissionSnapshotRead:      true,
		PermissionBorrowCreate:      true,
		PermissionMockSeed:          true,
		PermissionSourceDetail:      true,
	},
	RoleReviewer: {
		PermissionProjectRead:       true,
		PermissionProjectCreate:     true,
		PermissionCandidateRead:     true,
		PermissionCandidateWrite:    true,
		PermissionCandidateMerge:    true,
		PermissionCandidateReject:   true,
		PermissionMemoryRead:        true,
		PermissionSessionCreate:     true,
		PermissionSessionRead:       true,
		PermissionSnapshotReference: true,
		PermissionSnapshotRead:      true,
		PermissionBorrowCreate:      true,
		PermissionMockSeed:          true,
		PermissionFailureRead:       true,
		PermissionSourceDetail:      true,
	},
	RoleAdmin: {
		PermissionProjectRead:       true,
		PermissionProjectCreate:     true,
		PermissionProjectDelete:     true,
		PermissionCandidateRead:     true,
		PermissionCandidateWrite:    true,
		PermissionCandidateMerge:    true,
		PermissionCandidateReject:   true,
		PermissionMemoryRead:        true,
		PermissionSessionCreate:     true,
		PermissionSessionRead:       true,
		PermissionSnapshotReference: true,
		PermissionSnapshotRead:      true,
		PermissionCrossProjectGrant: true,
		PermissionBorrowCreate:      true,
		PermissionFailureRead:       true,
		PermissionAuditRead:         true,
		PermissionMockSeed:          true,
		PermissionSourceDetail:      true,
	},
}

type Actor struct {
	UserID      string   `json:"userId"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
}

func (a Actor) Can(permission string) bool {
	for _, item := range a.Permissions {
		if item == permission {
			return true
		}
	}
	return false
}

type TimeRange struct {
	ValidFrom  time.Time  `json:"validFrom"`
	ValidUntil *time.Time `json:"validUntil,omitempty"`
}

func (r TimeRange) ActiveAt(now time.Time) bool {
	if !r.ValidFrom.IsZero() && now.Before(r.ValidFrom) {
		return false
	}
	if r.ValidUntil != nil && now.After(*r.ValidUntil) {
		return false
	}
	return true
}

type Source struct {
	Kind       string  `json:"kind"`
	Label      string  `json:"label"`
	Reference  string  `json:"reference,omitempty"`
	Version    string  `json:"version,omitempty"`
	Excerpt    string  `json:"excerpt,omitempty"`
	Confidence float64 `json:"confidence,omitempty"`
}

type Project struct {
	ID           string     `json:"id"`
	UserID       string     `json:"userId"`
	Name         string     `json:"name"`
	Status       string     `json:"status"`
	CreatedAt    time.Time  `json:"createdAt"`
	DeletedAt    *time.Time `json:"deletedAt,omitempty"`
	DeleteReason string     `json:"deleteReason,omitempty"`
}

type Candidate struct {
	ID              string     `json:"id"`
	UserID          string     `json:"userId"`
	ProjectID       string     `json:"projectId"`
	Purpose         string     `json:"purpose"`
	Key             string     `json:"key"`
	Value           string     `json:"value"`
	Title           string     `json:"title,omitempty"`
	Status          string     `json:"status"`
	Validity        TimeRange  `json:"validity"`
	Source          Source     `json:"source"`
	Confidence      float64    `json:"confidence"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
	DecidedAt       *time.Time `json:"decidedAt,omitempty"`
	DecisionActorID string     `json:"decisionActorId,omitempty"`
	RejectionReason string     `json:"rejectionReason,omitempty"`
	MergedMemoryID  string     `json:"mergedMemoryId,omitempty"`
	InvalidatedAt   *time.Time `json:"invalidatedAt,omitempty"`
	InvalidReason   string     `json:"invalidReason,omitempty"`
	PreviousStatus  string     `json:"previousStatus,omitempty"`
}

type Memory struct {
	ID                    string     `json:"id"`
	UserID                string     `json:"userId"`
	ProjectID             string     `json:"projectId"`
	Purpose               string     `json:"purpose"`
	Key                   string     `json:"key"`
	Value                 string     `json:"value"`
	Status                string     `json:"status"`
	Version               int        `json:"version"`
	Validity              TimeRange  `json:"validity"`
	Source                Source     `json:"source"`
	CandidateID           string     `json:"candidateId,omitempty"`
	PreviousMemoryID      string     `json:"previousMemoryId,omitempty"`
	SupersededByMemoryID  string     `json:"supersededByMemoryId,omitempty"`
	OriginProjectID       string     `json:"originProjectId,omitempty"`
	BorrowAuthorizationID string     `json:"borrowAuthorizationId,omitempty"`
	BorrowedFromMemoryID  string     `json:"borrowedFromMemoryId,omitempty"`
	CreatedAt             time.Time  `json:"createdAt"`
	UpdatedAt             time.Time  `json:"updatedAt"`
	InvalidatedAt         *time.Time `json:"invalidatedAt,omitempty"`
	InvalidReason         string     `json:"invalidReason,omitempty"`
}

type Authorization struct {
	ID              string     `json:"id"`
	UserID          string     `json:"userId"`
	Type            string     `json:"type"`
	SourceProjectID string     `json:"sourceProjectId"`
	TargetProjectID string     `json:"targetProjectId"`
	Purpose         string     `json:"purpose"`
	MemoryID        string     `json:"memoryId,omitempty"`
	ConsentText     string     `json:"consentText"`
	Confirmed       bool       `json:"confirmed"`
	GrantedBy       string     `json:"grantedBy"`
	Status          string     `json:"status"`
	CreatedAt       time.Time  `json:"createdAt"`
	ExpiresAt       *time.Time `json:"expiresAt,omitempty"`
	RevokedAt       *time.Time `json:"revokedAt,omitempty"`
	RevokeReason    string     `json:"revokeReason,omitempty"`
}

type Session struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	ProjectID string    `json:"projectId"`
	Purpose   string    `json:"purpose"`
	Label     string    `json:"label,omitempty"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type FailureRecord struct {
	ID           string         `json:"id"`
	At           time.Time      `json:"at"`
	ActorID      string         `json:"actorId"`
	Role         string         `json:"role"`
	Operation    string         `json:"operation"`
	Code         string         `json:"code"`
	Message      string         `json:"message"`
	HTTPStatus   int            `json:"httpStatus"`
	ProjectID    string         `json:"projectId,omitempty"`
	ResourceType string         `json:"resourceType,omitempty"`
	ResourceID   string         `json:"resourceId,omitempty"`
	Details      map[string]any `json:"details,omitempty"`
}

type AuditEvent struct {
	ID           string         `json:"id"`
	At           time.Time      `json:"at"`
	ActorID      string         `json:"actorId"`
	Role         string         `json:"role"`
	Action       string         `json:"action"`
	ResourceType string         `json:"resourceType"`
	ResourceID   string         `json:"resourceId"`
	Result       string         `json:"result"`
	Details      map[string]any `json:"details,omitempty"`
}

type SnapshotRecord struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	Path      string    `json:"path"`
	At        time.Time `json:"at"`
	ActorID   string    `json:"actorId"`
	Role      string    `json:"role"`
	ProjectID string    `json:"projectId,omitempty"`
	Purpose   string    `json:"purpose,omitempty"`
	Redacted  bool      `json:"redacted"`
	ItemCount int       `json:"itemCount"`
	SHA256    string    `json:"sha256"`
}

type State struct {
	Sequence       int64            `json:"sequence"`
	Projects       []Project        `json:"projects"`
	Candidates     []Candidate      `json:"candidates"`
	Memories       []Memory         `json:"memories"`
	Authorizations []Authorization  `json:"authorizations"`
	Sessions       []Session        `json:"sessions"`
	Snapshots      []SnapshotRecord `json:"snapshots"`
	Failures       []FailureRecord  `json:"failures"`
	Audit          []AuditEvent     `json:"audit"`
}

type SnapshotFile struct {
	Schema           string         `json:"schema"`
	Service          string         `json:"service"`
	APIVersion       string         `json:"apiVersion"`
	SnapshotID       string         `json:"snapshotId"`
	Kind             string         `json:"kind"`
	CreatedAt        time.Time      `json:"createdAt"`
	Principal        Actor          `json:"principal"`
	PermissionScoped bool           `json:"permissionScoped"`
	Redacted         bool           `json:"redacted"`
	Scope            map[string]any `json:"scope,omitempty"`
	Items            []any          `json:"items"`
	Metadata         map[string]any `json:"metadata,omitempty"`
}

func mustJSON(v any) []byte {
	b, _ := json.MarshalIndent(v, "", "  ")
	return b
}
