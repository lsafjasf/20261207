// Package domain defines the handoff, memory authorization, lease, run,
// and historical snapshot vocabulary used by the delegation service.
package domain

import (
	"errors"
	"sync"
	"time"
)

const SchemaVersion = 1

// Sentinel errors are mapped to HTTP status codes by the API layer.
var (
	ErrInvalidArgument = errors.New("invalid argument")
	ErrNotFound        = errors.New("record not found")
	ErrPermission      = errors.New("permission denied")
	ErrConflict        = errors.New("conflicting state")
	ErrExpired         = errors.New("authorization or lease expired")
	ErrSnapshot        = errors.New("run number or historical snapshot verification failed")
)

// Actor is the authenticated caller identity carried by JSON requests or
// X-Actor-* headers.
type Actor struct {
	ID   string `json:"id"`
	Role string `json:"role"`
}

// Roles are intentionally small and explicit. Management actions require a
// manager or administrator; recall is authorized by a grant, not by role.
const (
	RoleCoordinator = "coordinator"
	RoleManager     = "manager"
	RoleAuditor     = "auditor"
	RoleSecurity    = "security"
	RoleAgent       = "agent"
	RoleAdmin       = "admin"
)

// Clock is injectable so expiry and lease tests are deterministic.
type Clock interface {
	Now() time.Time
}

// RealClock returns wall-clock time.
type RealClock struct{}

func (RealClock) Now() time.Time { return time.Now() }

// FakeClock is a mutable clock for local mock and test scenarios.
type FakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func NewFakeClock(t time.Time) *FakeClock { return &FakeClock{t: t} }

func (c *FakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *FakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// Source records where a memory, authorization decision, or lease came from.
type Source struct {
	Type       string    `json:"type"`
	Ref        string    `json:"ref"`
	Author     string    `json:"author,omitempty"`
	Version    string    `json:"version,omitempty"`
	CapturedAt time.Time `json:"capturedAt,omitempty"`
}

const (
	MemoryActive             = "active"
	MemoryRevoked            = "revoked"
	MemoryExpired            = "expired"
	ClassificationNormal     = "normal"
	ClassificationInternal   = "internal"
	ClassificationRestricted = "restricted"
)

// Memory is a recallable fact or artifact in a task memory catalog.
type Memory struct {
	ID                 string    `json:"id"`
	TaskID             string    `json:"taskId"`
	OwnerAgentID       string    `json:"ownerAgentId"`
	Title              string    `json:"title"`
	Summary            string    `json:"summary"`
	Content            string    `json:"content,omitempty"`
	Classification     string    `json:"classification"`
	Scopes             []string  `json:"scopes"`
	Source             Source    `json:"source"`
	Version            int       `json:"version"`
	Status             string    `json:"status"`
	RetentionExpiresAt time.Time `json:"retentionExpiresAt,omitempty"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

// AvailableAt reports whether the memory may be selected at t.
func (m Memory) AvailableAt(t time.Time) bool {
	if m.Status != MemoryActive {
		return false
	}
	return m.RetentionExpiresAt.IsZero() || t.Before(m.RetentionExpiresAt)
}

// Agent is a registered old or new executor.
type Agent struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Role         string    `json:"role"`
	Capabilities []string  `json:"capabilities"`
	Status       string    `json:"status"`
	CreatedAt    time.Time `json:"createdAt"`
}

const (
	RunRunning   = "running"
	RunCreated   = "created"
	RunSucceeded = "succeeded"
	RunFailed    = "failed"
	RunCompleted = "completed"
	RunRevoked   = "revoked"
)

// Run is the monotonic execution/run-number anchor for a delegation.
type Run struct {
	ID            string     `json:"id"`
	Number        int64      `json:"number"`
	TaskID        string     `json:"taskId"`
	HandoffID     string     `json:"handoffId,omitempty"`
	SourceAgentID string     `json:"sourceAgentId"`
	TargetAgentID string     `json:"targetAgentId"`
	Status        string     `json:"status"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	TerminatedAt  *time.Time `json:"terminatedAt,omitempty"`
}

const (
	ItemPending   = "pending"
	ItemConfirmed = "confirmed"
	ItemRejected  = "rejected"
)

// ChecklistItem is one trimmed memory deadline/access decision.
type ChecklistItem struct {
	ID                   string     `json:"id"`
	Sequence             int        `json:"sequence"`
	MemoryID             string     `json:"memoryId"`
	MemoryVersion        int        `json:"memoryVersion"`
	Title                string     `json:"title"`
	Summary              string     `json:"summary"`
	Classification       string     `json:"classification"`
	Scopes               []string   `json:"scopes"`
	Source               Source     `json:"source"`
	Deadline             time.Time  `json:"deadline"`
	ConfirmationDeadline time.Time  `json:"confirmationDeadline,omitempty"`
	Required             bool       `json:"required"`
	Status               string     `json:"status"`
	Note                 string     `json:"note,omitempty"`
	ConfirmedBy          *Actor     `json:"confirmedBy,omitempty"`
	ConfirmedAt          *time.Time `json:"confirmedAt,omitempty"`
	GrantID              string     `json:"grantId,omitempty"`
}

// Exclusion explains why a catalog memory was trimmed out of the checklist.
type Exclusion struct {
	MemoryID string    `json:"memoryId"`
	Title    string    `json:"title"`
	Reason   string    `json:"reason"`
	Source   Source    `json:"source"`
	At       time.Time `json:"at"`
}

const (
	HandoffDraft      = "draft"
	HandoffConfirming = "confirming"
	HandoffReady      = "ready"
	HandoffSucceeded  = "succeeded"
	HandoffFailed     = "failed"
	HandoffCompleted  = "completed"
	HandoffRevoked    = "revoked"
)

// Handoff is one cross-agent delegation package and its stepwise checklist.
type Handoff struct {
	ID                string          `json:"id"`
	RunID             string          `json:"runId"`
	RunNumber         int64           `json:"runNumber"`
	TaskID            string          `json:"taskId"`
	SourceAgentID     string          `json:"sourceAgentId"`
	TargetAgentID     string          `json:"targetAgentId"`
	Status            string          `json:"status"`
	Checklist         []ChecklistItem `json:"checklist"`
	Excluded          []Exclusion     `json:"excluded"`
	LeaseID           string          `json:"leaseId,omitempty"`
	GrantIDs          []string        `json:"grantIds"`
	FailureReason     string          `json:"failureReason,omitempty"`
	TerminationReason string          `json:"terminationReason,omitempty"`
	LeaseTTL          time.Duration   `json:"leaseTtl,omitempty"`
	CreatedAt         time.Time       `json:"createdAt"`
	UpdatedAt         time.Time       `json:"updatedAt"`
	ActivatedAt       *time.Time      `json:"activatedAt,omitempty"`
	TerminatedAt      *time.Time      `json:"terminatedAt,omitempty"`
}

const (
	GrantProposed  = "proposed"
	GrantConfirmed = "confirmed"
	GrantActive    = "active"
	GrantRevoked   = "revoked"
	GrantExpired   = "expired"
	GrantDenied    = "denied"
)

// Grant is a persisted memory authorization record with its decision source.
type Grant struct {
	ID            string     `json:"id"`
	HandoffID     string     `json:"handoffId"`
	RunID         string     `json:"runId"`
	RunNumber     int64      `json:"runNumber"`
	TaskID        string     `json:"taskId"`
	AgentID       string     `json:"agentId"`
	MemoryID      string     `json:"memoryId"`
	MemoryVersion int        `json:"memoryVersion"`
	Scopes        []string   `json:"scopes"`
	Access        string     `json:"access"`
	Status        string     `json:"status"`
	Source        Source     `json:"source"`
	MemorySource  Source     `json:"memorySource"`
	LeaseID       string     `json:"leaseId,omitempty"`
	CreatedAt     time.Time  `json:"createdAt"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	ConfirmedAt   *time.Time `json:"confirmedAt,omitempty"`
	GrantedAt     *time.Time `json:"grantedAt,omitempty"`
	ExpiresAt     time.Time  `json:"expiresAt"`
	RevokedAt     *time.Time `json:"revokedAt,omitempty"`
	RevokeReason  string     `json:"revokeReason,omitempty"`
}

const (
	LeasePending  = "pending"
	LeaseActive   = "active"
	LeaseReleased = "released"
	LeaseExpired  = "expired"
	LeaseRevoked  = "revoked"
)

// Lease is the time-bounded task execution lease backing recall.
type Lease struct {
	ID         string     `json:"id"`
	HandoffID  string     `json:"handoffId,omitempty"`
	RunID      string     `json:"runId"`
	RunNumber  int64      `json:"runNumber"`
	TaskID     string     `json:"taskId"`
	AgentID    string     `json:"agentId"`
	Resource   string     `json:"resource"`
	Scopes     []string   `json:"scopes"`
	Status     string     `json:"status"`
	Source     Source     `json:"source"`
	IssuedAt   time.Time  `json:"issuedAt"`
	ExpiresAt  time.Time  `json:"expiresAt"`
	ReleasedAt *time.Time `json:"releasedAt,omitempty"`
	RevokedAt  *time.Time `json:"revokedAt,omitempty"`
	Reason     string     `json:"reason,omitempty"`
}

// ActiveAt reports whether the lease is usable at t.
func (l Lease) ActiveAt(t time.Time) bool {
	return l.Status == LeaseActive && t.Before(l.ExpiresAt)
}

// Event is an append-only audit event.
type Event struct {
	Sequence  int64          `json:"sequence"`
	ID        string         `json:"id"`
	At        time.Time      `json:"at"`
	Type      string         `json:"type"`
	Actor     Actor          `json:"actor,omitempty"`
	RunNumber int64          `json:"runNumber,omitempty"`
	HandoffID string         `json:"handoffId,omitempty"`
	Resource  string         `json:"resource,omitempty"`
	Decision  string         `json:"decision,omitempty"`
	Reason    string         `json:"reason,omitempty"`
	Details   map[string]any `json:"details,omitempty"`
}

// Snapshot is a hash-chained historical state marker for a run/handoff.
type Snapshot struct {
	Sequence     int64          `json:"sequence"`
	ID           string         `json:"id"`
	RunID        string         `json:"runId"`
	RunNumber    int64          `json:"runNumber"`
	HandoffID    string         `json:"handoffId"`
	Kind         string         `json:"kind"`
	At           time.Time      `json:"at"`
	PreviousHash string         `json:"previousHash"`
	Hash         string         `json:"hash"`
	Summary      map[string]any `json:"summary"`
}

// Meta holds monotonic sequences and on-disk schema metadata.
type Meta struct {
	SchemaVersion    int   `json:"schemaVersion"`
	RunSequence      int64 `json:"runSequence"`
	SnapshotSequence int64 `json:"snapshotSequence"`
	EventSequence    int64 `json:"eventSequence"`
	Seeded           bool  `json:"seeded"`
}

// Data is the complete persisted service state.
type Data struct {
	Meta      Meta       `json:"meta"`
	Agents    []Agent    `json:"agents"`
	Memories  []Memory   `json:"memories"`
	Runs      []Run      `json:"runs"`
	Handoffs  []Handoff  `json:"handoffs"`
	Grants    []Grant    `json:"authorizations"`
	Leases    []Lease    `json:"leases"`
	Snapshots []Snapshot `json:"snapshots"`
	Events    []Event    `json:"events"`
}

// ReconcileReport is the result of run-number and snapshot verification.
type ReconcileReport struct {
	OK                   bool      `json:"ok"`
	CheckedAt            time.Time `json:"checkedAt"`
	RunCount             int       `json:"runCount"`
	SnapshotCount        int       `json:"snapshotCount"`
	GrantCount           int       `json:"authorizationCount"`
	LeaseCount           int       `json:"leaseCount"`
	ActiveGrantCount     int       `json:"activeAuthorizationCount"`
	ActiveLeaseCount     int       `json:"activeLeaseCount"`
	ExpiredLeaseCount    int       `json:"expiredLeaseCount"`
	RunNumbersOK         bool      `json:"runNumbersOk"`
	SnapshotChainOK      bool      `json:"snapshotChainOk"`
	ReferencesOK         bool      `json:"referencesOk"`
	TerminalRevocationOK bool      `json:"terminalRevocationOk"`
	Mismatches           []string  `json:"mismatches"`
}
