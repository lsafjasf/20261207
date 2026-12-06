package memoryexport

import (
	"encoding/json"
	"time"
)

type Role string

const (
	RoleOwner   Role = "owner"
	RoleAdmin   Role = "admin"
	RoleMember  Role = "member"
	RoleViewer  Role = "viewer"
	RoleAuditor Role = "auditor"
)

type Scope string

const (
	ScopePrivate Scope = "private"
	ScopeTeam    Scope = "team"
	ScopeTenant  Scope = "tenant"
)

type ResourceKind string

const (
	ResourceMemories       ResourceKind = "memories"
	ResourceValidationRuns ResourceKind = "validation_runs"
	ResourceTombstones     ResourceKind = "tombstones"
	ResourceAuthorizations ResourceKind = "authorizations"
)

type ImportStatus string

const (
	ImportStatusProcessing    ImportStatus = "processing"
	ImportStatusCompleted     ImportStatus = "completed"
	ImportStatusPartial       ImportStatus = "partial"
	ImportStatusPendingReview ImportStatus = "pending_review"
	ImportStatusFailed        ImportStatus = "failed"
)

type ProcessingState string

const (
	ProcessingReceived       ProcessingState = "received"
	ProcessingRunning        ProcessingState = "processing"
	ProcessingAwaitingReview ProcessingState = "awaiting_review"
	ProcessingCompleted      ProcessingState = "completed"
	ProcessingFailed         ProcessingState = "failed"
)

// Memory is the local, authoritative representation. SensitiveFields is a
// local-only fixture used to prove that exports never copy raw secrets.
type Memory struct {
	ID              string            `json:"id"`
	TenantID        string            `json:"tenant_id"`
	OwnerID         string            `json:"owner_id"`
	Scope           Scope             `json:"scope"`
	Kind            string            `json:"kind"`
	Title           string            `json:"title"`
	Content         string            `json:"content"`
	Purposes        []string          `json:"purposes"`
	SensitiveFields map[string]string `json:"sensitive_fields,omitempty"`
	Version         uint64            `json:"version"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

type ValidationRun struct {
	ID              string         `json:"id"`
	TenantID        string         `json:"tenant_id"`
	OwnerID         string         `json:"owner_id"`
	Scope           Scope          `json:"scope"`
	Check           string         `json:"check"`
	Status          string         `json:"status"`
	ExecutionResult map[string]any `json:"execution_result"`
	Purposes        []string       `json:"purposes"`
	Version         uint64         `json:"version"`
	ExecutedAt      time.Time      `json:"executed_at"`
}

type Tombstone struct {
	MemoryID  string    `json:"memory_id"`
	TenantID  string    `json:"tenant_id"`
	Version   uint64    `json:"version"`
	DeletedAt time.Time `json:"deleted_at"`
	Reason    string    `json:"reason"`
	Source    string    `json:"source"`
}

type AuthorizationGrant struct {
	ID           string    `json:"id"`
	TenantID     string    `json:"tenant_id"`
	SubjectID    string    `json:"subject_id"`
	Role         Role      `json:"role"`
	MemoryScopes []Scope   `json:"memory_scopes"`
	Purposes     []string  `json:"purposes"`
	Version      uint64    `json:"version"`
	GrantedAt    time.Time `json:"granted_at"`
	Revoked      bool      `json:"revoked"`
}

type ExportRequest struct {
	TenantID     string         `json:"tenant_id"`
	ActorID      string         `json:"actor_id"`
	Role         Role           `json:"role"`
	Purpose      string         `json:"purpose"`
	Resources    []ResourceKind `json:"resources,omitempty"`
	MemoryScopes []Scope        `json:"memory_scopes,omitempty"`
}

type ImportRequest struct {
	TenantID     string         `json:"tenant_id"`
	ActorID      string         `json:"actor_id"`
	Role         Role           `json:"role"`
	Purpose      string         `json:"purpose"`
	Resources    []ResourceKind `json:"resources,omitempty"`
	MemoryScopes []Scope        `json:"memory_scopes,omitempty"`
	PackageBytes []byte         `json:"-"`
}

type FieldPurpose struct {
	Path        string `json:"path"`
	Purpose     string `json:"purpose"`
	Sensitivity string `json:"sensitivity"`
}

type PackageFile struct {
	Path    string `json:"path"`
	SHA256  string `json:"sha256"`
	Records int    `json:"records"`
	Version uint64 `json:"version,omitempty"`
}

type Manifest struct {
	SchemaVersion  string         `json:"schema_version"`
	PackageID      string         `json:"package_id"`
	TenantID       string         `json:"tenant_id"`
	Purpose        string         `json:"purpose"`
	CreatedAt      time.Time      `json:"created_at"`
	Producer       string         `json:"producer"`
	Role           Role           `json:"role"`
	Resources      []ResourceKind `json:"resources"`
	MemoryScopes   []Scope        `json:"memory_scopes,omitempty"`
	FieldCatalog   []FieldPurpose `json:"field_catalog"`
	ExcludedFields []FieldPurpose `json:"excluded_fields,omitempty"`
	Files          []PackageFile  `json:"files"`
	Counts         map[string]int `json:"counts"`
}

type ExportArtifact struct {
	ID        string
	Manifest  Manifest
	Files     map[string][]byte
	Archive   []byte
	CreatedAt time.Time
}

type MemoryExport struct {
	ID            string    `json:"id"`
	TenantID      string    `json:"tenant_id"`
	OwnerID       string    `json:"owner_id"`
	Scope         Scope     `json:"scope"`
	Kind          string    `json:"kind"`
	Title         string    `json:"title"`
	Content       string    `json:"content"`
	ContentSHA256 string    `json:"content_sha256"`
	Purpose       string    `json:"purpose"`
	Version       uint64    `json:"version"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type ValidationRunExport struct {
	ID              string         `json:"id"`
	TenantID        string         `json:"tenant_id"`
	OwnerID         string         `json:"owner_id"`
	Scope           Scope          `json:"scope"`
	Check           string         `json:"check"`
	Status          string         `json:"status"`
	ExecutionResult map[string]any `json:"execution_result"`
	ResultPreview   string         `json:"result_preview"`
	ResultSHA256    string         `json:"result_sha256"`
	Purpose         string         `json:"purpose"`
	Version         uint64         `json:"version"`
	ExecutedAt      time.Time      `json:"executed_at"`
}

type ExportFile[T any] struct {
	SchemaVersion string `json:"schema_version"`
	TenantID      string `json:"tenant_id"`
	Purpose       string `json:"purpose"`
	Version       uint64 `json:"version,omitempty"`
	Records       []T    `json:"records"`
}

type ImportFailure struct {
	Stage      string    `json:"stage"`
	EntityType string    `json:"entity_type"`
	EntityID   string    `json:"entity_id,omitempty"`
	Code       string    `json:"code"`
	Message    string    `json:"message"`
	Source     string    `json:"source,omitempty"`
	RecordedAt time.Time `json:"recorded_at"`
}

type ConflictSource struct {
	Side       string          `json:"side"`
	Source     string          `json:"source"`
	TenantID   string          `json:"tenant_id"`
	Version    uint64          `json:"version"`
	SHA256     string          `json:"sha256"`
	Payload    json.RawMessage `json:"payload"`
	ObservedAt time.Time       `json:"observed_at"`
}

type Conflict struct {
	ID               string         `json:"id"`
	ImportID         string         `json:"import_id"`
	TenantID         string         `json:"tenant_id"`
	EntityType       string         `json:"entity_type"`
	EntityID         string         `json:"entity_id"`
	Status           string         `json:"status"`
	ProcessingStatus string         `json:"processing_status"`
	ResolutionStatus string         `json:"resolution_status"`
	Current          ConflictSource `json:"current"`
	Incoming         ConflictSource `json:"incoming"`
	CreatedAt        time.Time      `json:"created_at"`
	ResolvedAt       *time.Time     `json:"resolved_at,omitempty"`
	ResolvedBy       string         `json:"resolved_by,omitempty"`
	Resolution       string         `json:"resolution,omitempty"`
}

type ImportCounts struct {
	Restored   int `json:"restored"`
	Skipped    int `json:"skipped"`
	Conflicts  int `json:"conflicts"`
	Tombstones int `json:"tombstones"`
	Failures   int `json:"failures"`
}

type ImportJob struct {
	ID              string          `json:"id"`
	TenantID        string          `json:"tenant_id"`
	ActorID         string          `json:"actor_id"`
	Role            Role            `json:"role"`
	Purpose         string          `json:"purpose"`
	PackageID       string          `json:"package_id,omitempty"`
	Status          ImportStatus    `json:"status"`
	ProcessingState ProcessingState `json:"processing_state"`
	Resources       []ResourceKind  `json:"resources"`
	MemoryScopes    []Scope         `json:"memory_scopes,omitempty"`
	Counts          ImportCounts    `json:"counts"`
	Failures        []ImportFailure `json:"failures"`
	ConflictIDs     []string        `json:"conflict_ids,omitempty"`
	CreatedAt       time.Time       `json:"created_at"`
	CompletedAt     *time.Time      `json:"completed_at,omitempty"`
}

type ImportResult struct {
	Job *ImportJob `json:"job"`
}
