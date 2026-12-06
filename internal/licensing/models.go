package licensing

import "time"

// AssetKind enumerates the cross-modal asset types tracked by the matrix.
type AssetKind string

const (
	AssetImage    AssetKind = "image"
	AssetAudio    AssetKind = "audio"
	AssetDocument AssetKind = "document"
)

// LicenseGrant is one cell of the authorization matrix: whether an asset may
// be used for a purpose in a region under a license.
type LicenseGrant struct {
	LicenseID string `json:"licenseId"`
	Purpose   string `json:"purpose"`
	Region    string `json:"region"`
	Allowed   bool   `json:"allowed"`
}

// Asset is a source piece of cross-modal material.
type Asset struct {
	ID        string         `json:"id"`
	Kind      AssetKind      `json:"kind"`
	Name      string         `json:"name"`
	LicenseID string         `json:"licenseId"`
	Grants    []LicenseGrant `json:"grants"`
}

// Lease describes a resource lease held by derived content.
type Lease struct {
	ID        string    `json:"id"`
	Holder    string    `json:"holder"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// DerivedContent is content produced from a source asset.
type DerivedContent struct {
	ID           string   `json:"id"`
	AssetID      string   `json:"assetId"`
	Purpose      string   `json:"purpose"`
	Region       string   `json:"region"`
	Version      int      `json:"version"`
	Status       string   `json:"status"` // processing status: ready, processing, blocked
	Permissions  []string `json:"permissions"`
	Lease        *Lease   `json:"lease,omitempty"`
	PendingSince string   `json:"pendingSince,omitempty"`
}

// ExportRecord is a historical export; PurposeID is frozen at export time.
type ExportRecord struct {
	ID         string    `json:"id"`
	DerivedID  string    `json:"derivedId"`
	Version    int       `json:"version"`
	PurposeID  string    `json:"purposeId"` // original purpose identifier, never rewritten
	ExportedAt time.Time `json:"exportedAt"`
}

// ItemState is the per-item approval state inside a change request.
type ItemState string

const (
	ItemPending  ItemState = "pending"
	ItemReplace  ItemState = "replacement_requested"
	ItemApproved ItemState = "approved"
	ItemConflict ItemState = "region_conflict"
)

// AffectedItem is one derived content entry impacted by a license change.
type AffectedItem struct {
	DerivedID  string    `json:"derivedId"`
	OldPurpose string    `json:"oldPurpose"`
	OldLicense string    `json:"oldLicense"`
	State      ItemState `json:"state"`
	Conflict   string    `json:"conflict,omitempty"`
}

// ChangeStage is the staged-approval phase of a license change.
type ChangeStage string

const (
	StageImpactListed ChangeStage = "impact_listed"
	StageItemReview   ChangeStage = "item_review"
	StageApproved     ChangeStage = "approved"
	StageFinalized    ChangeStage = "finalized"
)

// ChangeRequest tracks a license change through staged approval.
type ChangeRequest struct {
	ID         string         `json:"id"`
	AssetID    string         `json:"assetId"`
	OldLicense string         `json:"oldLicense"`
	NewLicense string         `json:"newLicense"`
	Stage      ChangeStage    `json:"stage"`
	Items      []AffectedItem `json:"items"`
	CreatedAt  time.Time      `json:"createdAt"`
}

// AuditRecord retains old values for authorization basis and is delivered
// to a JSON file.
type AuditRecord struct {
	Seq        int       `json:"seq"`
	At         time.Time `json:"at"`
	Action     string    `json:"action"`
	AssetID    string    `json:"assetId,omitempty"`
	DerivedID  string    `json:"derivedId,omitempty"`
	ChangeID   string    `json:"changeId,omitempty"`
	OldLicense string    `json:"oldLicense,omitempty"`
	NewLicense string    `json:"newLicense,omitempty"`
	OldPurpose string    `json:"oldPurpose,omitempty"`
	Detail     string    `json:"detail,omitempty"`
}
