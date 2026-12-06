package domain

import "time"

// Language identifiers supported by the mixed-language mock corpus.
const (
	LangGo     = "go"
	LangPython = "python"
	LangRust   = "rust"
	LangTS     = "typescript"
)

// Repository permission states.
const (
	PermGranted = "granted"
	PermRevoked = "revoked"
	PermExpired = "expired"
)

// Lease states.
const (
	LeaseActive   = "active"
	LeaseReleased = "released"
	LeaseExpired  = "expired"
)

// Cache states.
const (
	CacheFresh       = "fresh"
	CacheStale       = "stale"
	CacheInvalidated = "invalidated"
	CacheDeleted     = "deleted"
)

// Evidence and gap statuses.
const (
	EvidenceRouted  = "routed"
	EvidenceInvalid = "invalid"

	GapOpen     = "open"
	GapResolved = "resolved"
)

// Repository is a mock source repository. Permission changes invalidate
// every result derived from it.
type Repository struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Language     string     `json:"language"`
	Service      string     `json:"service"`
	Path         string     `json:"path"`
	Permission   string     `json:"permission"`
	GrantedAt    time.Time  `json:"granted_at"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
	RevokeReason string     `json:"revoke_reason,omitempty"`
}

// Fragment is one locally cached code snippet read from the mock corpus.
type Fragment struct {
	ID          string     `json:"id"`
	RepoID      string     `json:"repo_id"`
	Service     string     `json:"service"`
	Language    string     `json:"language"`
	Path        string     `json:"path"`
	Symbol      string     `json:"symbol"`
	Kind        string     `json:"kind"`
	Lines       [2]int     `json:"lines"`
	Content     string     `json:"content"`
	Fingerprint string     `json:"fingerprint"`
	CachedAt    time.Time  `json:"cached_at"`
	Status      string     `json:"status"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
	LeaseID     string     `json:"lease_id,omitempty"`
}

// Lease is a resource lease held against a cached fragment.
type Lease struct {
	ID         string     `json:"id"`
	FragmentID string     `json:"fragment_id"`
	RepoID     string     `json:"repo_id"`
	Holder     string     `json:"holder"`
	Reason     string     `json:"reason"`
	IssuedAt   time.Time  `json:"issued_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	ReleasedAt *time.Time `json:"released_at,omitempty"`
	Status     string     `json:"status"`
}

// CrossRepoReference is a dependency edge between two repositories.
type CrossRepoReference struct {
	ID           string `json:"id"`
	SourceRepo   string `json:"source_repo"`
	SourceSymbol string `json:"source_symbol"`
	TargetRepo   string `json:"target_repo"`
	TargetSymbol string `json:"target_symbol"`
	Relation     string `json:"relation"`
	SignatureOK  bool   `json:"signature_ok"`
	Note         string `json:"note,omitempty"`
}
