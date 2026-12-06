package memory

import (
	"encoding/json"
	"sync"
	"time"
)

// confirmationTTL is how long a prepared operation stays confirmable.
const confirmationTTL = 10 * time.Minute

// Service is the in-process memory merge service. All mutating methods hold
// the write lock and persist the affected JSON ledgers before returning.
type Service struct {
	store *Store
	clock func() time.Time

	mu         sync.Mutex
	sessions   []Session
	memories   []Memory
	conflicts  []Conflict
	operations []OperationPlan
	history    []HistoryEntry
	failures   []FailureRecord
}

// Config configures a Service.
type Config struct {
	DataDir string
	Clock   func() time.Time
}

// New loads (or initializes) the JSON ledgers in DataDir.
func New(cfg Config) (*Service, error) {
	store, err := NewStore(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	clock := cfg.Clock
	if clock == nil {
		clock = time.Now
	}
	s := &Service{store: store, clock: clock}
	if err := store.ReadJSON(fileSessions, &s.sessions); err != nil {
		return nil, err
	}
	if err := store.ReadJSON(fileMemories, &s.memories); err != nil {
		return nil, err
	}
	if err := store.ReadJSON(fileConflicts, &s.conflicts); err != nil {
		return nil, err
	}
	if err := store.ReadJSON(fileOperations, &s.operations); err != nil {
		return nil, err
	}
	if err := store.ReadJSON(fileHistory, &s.history); err != nil {
		return nil, err
	}
	if err := store.ReadJSON(fileFailures, &s.failures); err != nil {
		return nil, err
	}
	return s, nil
}

// Store returns the backing JSON store (used by replay reset/verification).
func (s *Service) Store() *Store { return s.store }

// Now returns the service clock.
func (s *Service) Now() time.Time { return s.clock() }

// Lock serializes external compound operations (used by the replay driver
// when it needs check-then-act sequences).
func (s *Service) Lock()   { s.mu.Lock() }
func (s *Service) Unlock() { s.mu.Unlock() }

func (s *Service) saveSessionsLocked() error  { return s.store.WriteJSON(fileSessions, s.sessions) }
func (s *Service) saveMemoriesLocked() error  { return s.store.WriteJSON(fileMemories, s.memories) }
func (s *Service) saveConflictsLocked() error { return s.store.WriteJSON(fileConflicts, s.conflicts) }
func (s *Service) saveOperationsLocked() error {
	return s.store.WriteJSON(fileOperations, s.operations)
}
func (s *Service) saveHistoryLocked() error  { return s.store.WriteJSON(fileHistory, s.history) }
func (s *Service) saveFailuresLocked() error { return s.store.WriteJSON(fileFailures, s.failures) }

func (s *Service) allMemoryIDsLocked() []string {
	ids := make([]string, 0, len(s.memories))
	for _, m := range s.memories {
		ids = append(ids, m.ID)
	}
	return ids
}

func (s *Service) findMemoryLocked(id string) *Memory {
	for i := range s.memories {
		if s.memories[i].ID == id {
			return &s.memories[i]
		}
	}
	return nil
}

func (s *Service) findSessionLocked(id string) *Session {
	for i := range s.sessions {
		if s.sessions[i].ID == id {
			return &s.sessions[i]
		}
	}
	return nil
}

func (s *Service) findConflictLocked(id string) *Conflict {
	for i := range s.conflicts {
		if s.conflicts[i].ID == id {
			return &s.conflicts[i]
		}
	}
	return nil
}

func (s *Service) findOperationLocked(id string) *OperationPlan {
	for i := range s.operations {
		if s.operations[i].ID == id {
			return &s.operations[i]
		}
	}
	return nil
}

// appendHistoryLocked appends a version/audit entry and returns it.
func (s *Service) appendHistoryLocked(entry HistoryEntry) HistoryEntry {
	entry.ID = nextID("hist", historyIDs(s.history))
	entry.Seq = len(s.history) + 1
	if entry.At.IsZero() {
		entry.At = s.clock()
	}
	s.history = append(s.history, entry)
	return entry
}

func historyIDs(entries []HistoryEntry) []string {
	ids := make([]string, 0, len(entries))
	for _, e := range entries {
		ids = append(ids, e.ID)
	}
	return ids
}

// appendFailureLocked records an audited failure and returns a pointer to the
// stored record so callers can attach detail before persistence.
func (s *Service) appendFailureLocked(code, message string, item SummaryItem, session *Session) *FailureRecord {
	rec := FailureRecord{
		ID:      nextID("fail", failureIDs(s.failures)),
		Seq:     len(s.failures) + 1,
		At:      s.clock(),
		Code:    code,
		Message: message,
		ItemID:  item.ItemID,
		Kind:    item.Kind,
	}
	if session != nil {
		rec.SessionID = session.ID
		rec.Source = session.Source
	}
	s.failures = append(s.failures, rec)
	return &s.failures[len(s.failures)-1]
}

func failureIDs(records []FailureRecord) []string {
	ids := make([]string, 0, len(records))
	for _, r := range records {
		ids = append(ids, r.ID)
	}
	return ids
}

// snapshotMemory returns a JSON snapshot of one memory for history before/after.
func snapshotMemory(m *Memory) json.RawMessage {
	data, err := json.Marshal(m)
	if err != nil {
		return nil
	}
	return data
}

// CreateSnapshot records a digest of the current memory set as a history
// snapshot. It is used by the mock replay to cross-check historical state.
func (s *Service) CreateSnapshot(label string) (*Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	refs := make([]MemoryRef, 0, len(s.memories))
	for _, m := range s.memories {
		refs = append(refs, MemoryRef{ID: m.ID, Kind: m.Kind, Status: m.Status, Version: m.Version, Fingerprint: m.Fingerprint})
	}
	snap := &Snapshot{Label: label, At: s.clock(), Digest: DigestRefs(refs), Refs: refs}
	s.appendHistoryLocked(HistoryEntry{Type: "snapshot", Summary: "历史快照：" + label, Snapshot: snap})
	if err := s.saveHistoryLocked(); err != nil {
		return nil, err
	}
	return snap, nil
}

// DeleteSession tombstones a session. After deletion the session can never
// contribute memories again; existing memories keep their provenance.
func (s *Service) DeleteSession(id string) (*Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	session := s.findSessionLocked(id)
	if session == nil {
		return nil, NewDomainError(CodeSessionNotFound, "会话不存在: "+id)
	}
	if session.Status == SessionDeleted {
		return session, nil
	}
	now := s.clock()
	session.Status = SessionDeleted
	session.DeletedAt = &now
	s.appendHistoryLocked(HistoryEntry{
		Type:      "session_deleted",
		SessionID: id,
		Summary:   "会话已删除并标记为墓碑，后续回放不得再贡献记忆: " + id,
	})
	if err := s.saveSessionsLocked(); err != nil {
		return nil, err
	}
	if err := s.saveHistoryLocked(); err != nil {
		return nil, err
	}
	return session, nil
}

// ListMemories returns a filtered copy of the memory set.
func (s *Service) ListMemories(filter Filter) []Memory {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Memory, 0, len(s.memories))
	q := NormalizeText(filter.Query)
	for _, m := range s.memories {
		if filter.Kind != "" && m.Kind != filter.Kind {
			continue
		}
		if filter.Status != "" && m.Status != MemoryStatus(filter.Status) {
			continue
		}
		if q != "" && !containsFold(NormalizeText(m.Text), q) && !containsFold(NormalizeText(m.Topic), q) {
			continue
		}
		out = append(out, m)
	}
	return out
}

func containsFold(haystack, needle string) bool {
	return len(needle) == 0 || indexFold(haystack, needle) >= 0
}

func indexFold(s, substr string) int {
	// NormalizeText already lowercases via Fields? No: Fields does not lower.
	// Compare case-insensitively with a simple scan over lowered copies.
	ls := lowerASCII(s)
	lsub := lowerASCII(substr)
	for i := 0; i+len(lsub) <= len(ls); i++ {
		if ls[i:i+len(lsub)] == lsub {
			return i
		}
	}
	return -1
}

func lowerASCII(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 32
		}
	}
	return string(b)
}

// GetMemory returns one memory by ID.
func (s *Service) GetMemory(id string) (*Memory, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.findMemoryLocked(id)
	if m == nil {
		return nil, NewDomainError(CodeMemoryNotFound, "记忆不存在: "+id)
	}
	copy := *m
	return &copy, nil
}

// ListSessions returns all sessions.
func (s *Service) ListSessions() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Session, len(s.sessions))
	copy(out, s.sessions)
	return out
}

// ListConflicts returns conflicts, optionally filtered by status.
func (s *Service) ListConflicts(status string) []Conflict {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Conflict, 0, len(s.conflicts))
	for _, c := range s.conflicts {
		if status != "" && c.Status != status {
			continue
		}
		out = append(out, c)
	}
	return out
}

// ListOperations returns all operation plans.
func (s *Service) ListOperations() []OperationPlan {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]OperationPlan, len(s.operations))
	copy(out, s.operations)
	return out
}

// GetOperation returns one plan by ID.
func (s *Service) GetOperation(id string) (*OperationPlan, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.findOperationLocked(id)
	if p == nil {
		return nil, NewDomainError(CodeOperationNotFound, "操作不存在: "+id)
	}
	copy := *p
	return &copy, nil
}

// ListHistory returns history entries, newest first when limit > 0.
func (s *Service) ListHistory(limit int) []HistoryEntry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]HistoryEntry, len(s.history))
	copy(out, s.history)
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

// ListFailures returns all failure records.
func (s *Service) ListFailures() []FailureRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]FailureRecord, len(s.failures))
	copy(out, s.failures)
	return out
}

// Stats returns counters for the dashboard and replay report.
func (s *Service) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := Stats{
		Sessions:       len(s.sessions),
		Memories:       len(s.memories),
		Operations:     len(s.operations),
		HistoryEntries: len(s.history),
		Failures:       len(s.failures),
	}
	for _, sess := range s.sessions {
		if sess.Status == SessionDeleted {
			st.DeletedSessions++
		}
	}
	for _, m := range s.memories {
		if m.Kind.LongTerm() {
			st.LongTerm++
		}
		if m.Temporary || m.Kind == KindTask {
			st.Temporary++
		}
		switch m.Status {
		case StatusActive:
			st.Active++
		case StatusConflicted:
			st.Conflicted++
		}
	}
	for _, c := range s.conflicts {
		if c.Status == "open" {
			st.ConflictsOpen++
		}
	}
	for _, op := range s.operations {
		if op.Status == OpStatusApplied {
			st.OperationsApplied++
		}
	}
	for _, h := range s.history {
		if h.Type == "snapshot" {
			st.Snapshots++
		}
	}
	return st
}
