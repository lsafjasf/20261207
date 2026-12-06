// Package interest implements an interest-tag inference service that never
// lets an inferred tag enter the personalization context without explicit,
// item-level user authorization.
package interest

import "time"

// Phase is the lifecycle state of a single inferred interest tag.
// Transitions are only allowed through Service methods.
type Phase string

const (
	// PhaseInferred: produced from fuzzy mock evidence, never authorized.
	PhaseInferred Phase = "inferred"
	// PhaseAuthorized: the user explicitly consented to this single tag.
	PhaseAuthorized Phase = "authorized"
	// PhaseEnabled: authorized and switched on for personalization use.
	PhaseEnabled Phase = "enabled"
	// PhaseDisabled: switched back off while the authorization is retained.
	PhaseDisabled Phase = "disabled"
	// PhaseRevoked: authorization withdrawn; tag can never be used again.
	PhaseRevoked Phase = "revoked"
)

// Evidence is the fuzzy local signal that backs an inference. It never
// contains personalization-grade certainty: Confidence is deliberately low.
type Evidence struct {
	Source     string  `json:"source"`
	Signal     string  `json:"signal"`
	Confidence float64 `json:"confidence"`
	ObservedAt string  `json:"observedAt"`
}

// Item is one inferred interest tag together with its consent lifecycle.
type Item struct {
	ID         string     `json:"id"`
	UserID     string     `json:"userId"`
	Tag        string     `json:"tag"`
	Phase      Phase      `json:"phase"`
	Evidences  []Evidence `json:"evidences"`
	InferredAt time.Time  `json:"inferredAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
	// RevokedAt is set once the user withdraws authorization.
	RevokedAt *time.Time `json:"revokedAt,omitempty"`
	// Reason records why the item was revoked or rejected.
	Reason string `json:"reason,omitempty"`
}

// AuthorizationSnapshot is an append-only record of a consent change.
// OldPhase preserves the previous state, so the full consent history can
// be reconstructed even after an item is revoked.
type AuthorizationSnapshot struct {
	ID        string    `json:"id"`
	ItemID    string    `json:"itemId"`
	UserID    string    `json:"userId"`
	Tag       string    `json:"tag"`
	Action    string    `json:"action"`
	OldPhase  Phase     `json:"oldPhase"`
	NewPhase  Phase     `json:"newPhase"`
	Purpose   string    `json:"purpose,omitempty"`
	Reason    string    `json:"reason,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// UsageRecord logs every attempt to use a tag, including denials. A usage
// record is appended before the personalization context is served.
type UsageRecord struct {
	ID         string    `json:"id"`
	ItemID     string    `json:"itemId,omitempty"`
	UserID     string    `json:"userId"`
	Tag        string    `json:"tag,omitempty"`
	Action     string    `json:"action"`
	Allowed    bool      `json:"allowed"`
	Reason     string    `json:"reason,omitempty"`
	ContextKey string    `json:"contextKey,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Lease is a time-bounded hold on a resource derived from an interest tag
// (for example a cached recommendation bundle). Revocation forces every
// related lease to release immediately.
type Lease struct {
	ID            string     `json:"id"`
	ItemID        string     `json:"itemId"`
	UserID        string     `json:"userId"`
	Resource      string     `json:"resource"`
	ExpiresAt     time.Time  `json:"expiresAt"`
	Released      bool       `json:"released"`
	ReleaseReason string     `json:"releaseReason,omitempty"`
	CreatedAt     time.Time  `json:"created"`
	ReleasedAt    *time.Time `json:"releasedAt,omitempty"`
}

// ConsentJournal is the on-disk JSON shape: append-only history plus the
// current item table. Old values live in Snapshots and Usage forever.
type ConsentJournal struct {
	Items        map[string]*Item        `json:"items"`
	Snapshots    []AuthorizationSnapshot `json:"snapshots"`
	Usage        []UsageRecord           `json:"usage"`
	Leases       map[string]*Lease       `json:"leases"`
	Sequence     int                     `json:"sequence"`
	CacheVersion int                     `json:"cacheVersion"`
}
