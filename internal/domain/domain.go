package domain

import (
	"errors"
	"fmt"
	"image"
	"time"
)

var (
	ErrNotFound         = errors.New("record not found")
	ErrPermissionDenied = errors.New("permission denied")
	ErrInvalidRequest   = errors.New("invalid request")
	ErrInvalidRect      = errors.New("invalid occlusion rectangle")
	ErrWorkflow         = errors.New("workflow step is not open")
	ErrRedactionBlocked = errors.New("redaction failed; model invocation blocked")
	ErrReceiptDelivery  = errors.New("receipt delivery failed")
	ErrPolicyRollback   = errors.New("policy rollback failed")
)

type Purpose string

const (
	PurposeModelTraining  Purpose = "model_training"
	PurposeModelInference Purpose = "model_inference"
	PurposeBoundaryReview Purpose = "boundary_review"
)

type MaskKind string

const (
	KindPersonalInfo MaskKind = "personal_info"
	KindInternalID   MaskKind = "internal_identifier"
	KindManualMask   MaskKind = "manual_mask"
)

type RegionSource string

const (
	SourceDetector RegionSource = "detector"
	SourceManual   RegionSource = "manual"
	SourceReviewed RegionSource = "reviewed"
)

type Status string

const (
	StatusCreated     Status = "created"
	StatusDetected    Status = "detected"
	StatusReviewing   Status = "reviewing"
	StatusReady       Status = "ready"
	StatusRedacted    Status = "redacted"
	StatusBlocked     Status = "blocked"
	StatusModelCalled Status = "model_called"
)

type Role string

const (
	RoleViewer   Role = "viewer"
	RoleOperator Role = "operator"
	RoleReviewer Role = "reviewer"
	RoleSecurity Role = "security"
	RoleAdmin    Role = "admin"
)

const (
	PermCaseRead       = "case:read"
	PermCaseCreate     = "case:create"
	PermDetectRun      = "detect:run"
	PermRegionWrite    = "region:write"
	PermRegionReview   = "region:review"
	PermRedactRun      = "redact:run"
	PermModelInvoke    = "model:invoke"
	PermOriginalAccess = "original:access"
	PermPolicyRead     = "policy:read"
	PermPolicyRollback = "policy:rollback"
	PermAuditRead      = "audit:read"
)

var RolePermissions = map[Role][]string{
	RoleViewer: {PermCaseRead, PermPolicyRead},
	RoleOperator: {
		PermCaseRead, PermCaseCreate, PermDetectRun, PermRegionWrite,
		PermRedactRun, PermModelInvoke, PermOriginalAccess, PermPolicyRead,
	},
	RoleReviewer: {
		PermCaseRead, PermDetectRun, PermRegionWrite, PermRegionReview,
		PermRedactRun, PermPolicyRead,
	},
	RoleSecurity: {
		PermCaseRead, PermOriginalAccess, PermPolicyRead, PermPolicyRollback, PermAuditRead,
	},
	RoleAdmin: {
		PermCaseRead, PermCaseCreate, PermDetectRun, PermRegionWrite, PermRegionReview,
		PermRedactRun, PermModelInvoke, PermOriginalAccess, PermPolicyRead,
		PermPolicyRollback, PermAuditRead,
	},
}

type Actor struct {
	ID   string `json:"id"`
	Role Role   `json:"role"`
}

func (a Actor) Permissions() []string {
	return append([]string(nil), RolePermissions[a.Role]...)
}

func (a Actor) HasPermission(permission string) bool {
	for _, candidate := range RolePermissions[a.Role] {
		if candidate == permission {
			return true
		}
	}
	return false
}

func (a Actor) Authorize(permission string) error {
	if a.ID == "" || a.Role == "" {
		return permissionErrorf("actor identity and role are required")
	}
	if !a.HasPermission(permission) {
		return permissionErrorf("actor %q with role %q lacks %s", a.ID, a.Role, permission)
	}
	return nil
}

type Rect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

func (r Rect) ImageRect() image.Rectangle {
	return image.Rect(r.X, r.Y, r.X+r.Width, r.Y+r.Height)
}

func (r Rect) Validate(bounds image.Rectangle) error {
	if r.Width <= 0 || r.Height <= 0 {
		return rectErrorf("width and height must be positive")
	}
	rect := r.ImageRect()
	if !rect.In(bounds) {
		return rectErrorf("rectangle %v is outside image bounds %v", rect, bounds)
	}
	return nil
}

type Region struct {
	ID         string       `json:"id"`
	Kind       MaskKind     `json:"kind"`
	Source     RegionSource `json:"source"`
	Rect       Rect         `json:"rect"`
	Confidence float64      `json:"confidence,omitempty"`
	Label      string       `json:"label,omitempty"`
	Protected  bool         `json:"protected"`
	ReviewedBy string       `json:"reviewed_by,omitempty"`
	ReviewedAt *time.Time   `json:"reviewed_at,omitempty"`
	CreatedAt  time.Time    `json:"created_at"`
	UpdatedAt  time.Time    `json:"updated_at"`
}

type RedactionManifest struct {
	ID            string    `json:"id"`
	CaseID        string    `json:"case_id"`
	PolicyVersion string    `json:"policy_version"`
	Purpose       Purpose   `json:"purpose"`
	Algorithm     string    `json:"algorithm"`
	Regions       []Region  `json:"regions"`
	SourceSHA256  string    `json:"source_sha256"`
	SafeSHA256    string    `json:"safe_sha256"`
	SafePath      string    `json:"safe_path"`
	ManifestPath  string    `json:"manifest_path,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

type RedactionState struct {
	Success     bool               `json:"success"`
	Manifest    *RedactionManifest `json:"manifest,omitempty"`
	Error       string             `json:"error,omitempty"`
	AttemptedAt time.Time          `json:"attempted_at"`
}

type ModelCall struct {
	ID             string    `json:"id"`
	Model          string    `json:"model"`
	Actor          Actor     `json:"actor"`
	Permissions    []string  `json:"permissions"`
	Status         string    `json:"status"`
	Reason         string    `json:"reason,omitempty"`
	ManifestID     string    `json:"manifest_id,omitempty"`
	RedactedSHA256 string    `json:"redacted_sha256,omitempty"`
	Response       string    `json:"response,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

type OriginalAccess struct {
	ID                string     `json:"id"`
	CaseID            string     `json:"case_id"`
	ImageID           string     `json:"image_id"`
	Actor             Actor      `json:"actor"`
	Permissions       []string   `json:"permissions"`
	RestorationReason string     `json:"restoration_reason"`
	Decision          string     `json:"decision"`
	ReceiptID         string     `json:"receipt_id"`
	OriginalSHA256    string     `json:"original_sha256"`
	CreatedAt         time.Time  `json:"created_at"`
	LastDownloadedAt  *time.Time `json:"last_downloaded_at,omitempty"`
}

type Snapshot struct {
	ID            string          `json:"id"`
	Action        string          `json:"action"`
	Actor         Actor           `json:"actor"`
	Permissions   []string        `json:"permissions,omitempty"`
	Status        Status          `json:"status"`
	PolicyVersion string          `json:"policy_version"`
	Note          string          `json:"note,omitempty"`
	Regions       []Region        `json:"regions"`
	Redaction     *RedactionState `json:"redaction,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
}

type Case struct {
	ID               string           `json:"id"`
	ImageID          string           `json:"image_id"`
	OriginalPath     string           `json:"original_path,omitempty"`
	OriginalSHA256   string           `json:"original_sha256"`
	Purpose          Purpose          `json:"purpose"`
	PolicyVersion    string           `json:"policy_version"`
	Status           Status           `json:"status"`
	Regions          []Region         `json:"regions"`
	ReviewConfirmed  bool             `json:"review_confirmed"`
	Redaction        *RedactionState  `json:"redaction,omitempty"`
	ModelCalls       []ModelCall      `json:"model_calls"`
	OriginalAccesses []OriginalAccess `json:"original_accesses"`
	History          []Snapshot       `json:"history"`
	CreatedAt        time.Time        `json:"created_at"`
	UpdatedAt        time.Time        `json:"updated_at"`
}

type Receipt struct {
	ID                  string    `json:"receipt_id"`
	Type                string    `json:"type"`
	DeliveredAt         time.Time `json:"delivered_at"`
	CaseID              string    `json:"case_id,omitempty"`
	ImageID             string    `json:"image_id,omitempty"`
	Operator            Actor     `json:"operator"`
	OperatorPermissions []string  `json:"operator_permissions"`
	Action              string    `json:"action"`
	RestorationReason   string    `json:"restoration_reason,omitempty"`
	Decision            string    `json:"decision"`
	AccessGrantID       string    `json:"access_grant_id,omitempty"`
	PolicyVersion       string    `json:"policy_version,omitempty"`
	FromPolicyVersion   string    `json:"from_policy_version,omitempty"`
	ToPolicyVersion     string    `json:"to_policy_version,omitempty"`
	Detail              string    `json:"detail,omitempty"`
	Checksum            string    `json:"checksum,omitempty"`
}

func permissionErrorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrPermissionDenied, fmt.Sprintf(format, args...))
}

func rectErrorf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidRect, fmt.Sprintf(format, args...))
}
