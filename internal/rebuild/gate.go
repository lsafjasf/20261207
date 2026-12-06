package rebuild

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"
)

// ErrWriteGateClosed is returned when a write to the new index
// structure is attempted while the gate is closed.
var ErrWriteGateClosed = errors.New("new-structure writes are forbidden: migration failed or gate not opened")

// WriteGate controls whether writes to the new index structure
// are allowed. It opens only after a migration succeeds and the
// caller's permission and data source have been verified.
type WriteGate struct {
	mu        sync.Mutex
	open      bool
	migrated  bool
	auditLog  []GateEvent
}

// GateEvent journals every gate decision for later audit.
type GateEvent struct {
	At      time.Time `json:"at"`
	Action  string    `json:"action"`
	Allowed bool      `json:"allowed"`
	Reason  string    `json:"reason"`
}

func NewWriteGate() *WriteGate { return &WriteGate{} }

// VerifyPermission checks the caller role and the data source
// before any migration or gate decision.
func VerifyPermission(role string, src Source) error {
	if role != "admin" && role != "rebuilder" {
		return fmt.Errorf("role %q lacks rebuild permission", role)
	}
	if src.Kind != "store" && src.Kind != "mock" {
		return fmt.Errorf("untrusted source kind %q", src.Kind)
	}
	if src.Kind == "store" {
		if st, err := os.Stat(src.Name); err != nil || !st.IsDir() {
			return fmt.Errorf("source directory %q not accessible", src.Name)
		}
	}
	return nil
}

// Migrate runs fn as the schema migration. On success the gate
// opens for new-structure writes; on any failure the gate stays
// (or is forced) closed so the new structure can never receive
// writes after a failed migration.
func (g *WriteGate) Migrate(role string, src Source, fn func() error) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if err := VerifyPermission(role, src); err != nil {
		g.open = false
		g.logLocked("migrate", false, err.Error())
		return err
	}
	if err := fn(); err != nil {
		g.open = false
		g.migrated = false
		g.logLocked("migrate", false, "migration failed: "+err.Error())
		return fmt.Errorf("migration failed, new-structure writes forbidden: %w", err)
	}
	g.migrated = true
	g.open = true
	g.logLocked("migrate", true, "migration ok, gate open")
	return nil
}

// AllowWrite reports whether a new-structure write may proceed.
func (g *WriteGate) AllowWrite() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if !g.open {
		g.logLocked("write", false, "gate closed")
		return ErrWriteGateClosed
	}
	g.logLocked("write", true, "gate open")
	return nil
}

// Close forces the gate shut (e.g. when a rebuild rolls back).
func (g *WriteGate) Close(reason string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.open = false
	g.logLocked("close", false, reason)
}

// Open reports the current gate state.
func (g *WriteGate) Open() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.open
}

// Audit returns a copy of the gate decision log.
func (g *WriteGate) Audit() []GateEvent {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make([]GateEvent, len(g.auditLog))
	copy(out, g.auditLog)
	return out
}

func (g *WriteGate) logLocked(action string, allowed bool, reason string) {
	g.auditLog = append(g.auditLog, GateEvent{
		At: time.Now().UTC(), Action: action, Allowed: allowed, Reason: reason,
	})
}
