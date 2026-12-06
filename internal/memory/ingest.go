package memory

import (
	"fmt"
	"strconv"
	"time"
)

// IngestSession merges one session summary into the memory store.
//
// Rules enforced here:
//   - A deleted session is a tombstone: the whole delivery is rejected and
//     audited as a session_deleted failure (deleted sessions cannot
//     re-contribute, even under mock replay).
//   - Invalid items are audited as invalid_item failures but do not abort
//     the rest of the session.
//   - The pair (session_id, item_id) is an event-level idempotency key:
//     redelivering the same event never adds a source or occurrence.
//   - Same (kind, normalized statement) collapses to one memory; each new
//     occurrence adds a source reference and increments Occurrences,
//     regardless of source or time.
//   - Same topic+kind with a different explicit value opens a conflict
//     instead of overwriting the current memory.
//   - task items are stored temporary and are never converted automatically.
func (s *Service) IngestSession(in SessionInput) (*IngestResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if in.SessionID == "" {
		return nil, NewDomainError(CodeInvalidInput, "session_id 不能为空")
	}
	now := s.clock()

	session := s.findSessionLocked(in.SessionID)
	if session == nil {
		s.sessions = append(s.sessions, Session{
			ID:        in.SessionID,
			Source:    in.Source,
			Label:     in.Label,
			Status:    SessionActive,
			CreatedAt: now,
		})
		session = s.findSessionLocked(in.SessionID)
	} else {
		if in.Source != "" {
			session.Source = in.Source
		}
		if in.Label != "" {
			session.Label = in.Label
		}
	}

	if session.Status == SessionDeleted {
		rec := s.appendFailureLocked(CodeSessionDeleted,
			"会话已删除，拒绝重新贡献记忆: "+in.SessionID,
			SummaryItem{ItemID: "", Kind: ""}, session)
		rec.Detail = map[string]string{
			"item_count": strconv.Itoa(len(in.Items)),
			"source":     session.Source,
		}
		s.appendHistoryLocked(HistoryEntry{
			Type:      "ingest_rejected",
			SessionID: in.SessionID,
			Summary:   "已删除会话的回放被拒绝: " + in.SessionID,
		})
		if err := s.saveFailuresLocked(); err != nil {
			return nil, err
		}
		if err := s.saveHistoryLocked(); err != nil {
			return nil, err
		}
		return nil, NewDomainError(CodeSessionDeleted, "会话 "+in.SessionID+" 已删除，不能重新贡献记忆")
	}

	result := &IngestResult{
		SessionID:   in.SessionID,
		Created:     []string{},
		Deduped:     []DedupEvent{},
		Rejected:    []FailureRecord{},
		ConflictIDs: []string{},
	}
	changed := false

	for i := range in.Items {
		item := in.Items[i]
		if item.ItemID == "" {
			item.ItemID = fmt.Sprintf("%s-item-%d", in.SessionID, i+1)
		}
		if !item.Kind.Valid() {
			rec := s.appendFailureLocked(CodeInvalidInput, "未知记忆类型: "+string(item.Kind), item, session)
			rec.Detail = map[string]string{"reason": "unknown_kind"}
			result.Rejected = append(result.Rejected, *rec)
			changed = true
			continue
		}
		text := NormalizeText(item.Text)
		if text == "" {
			rec := s.appendFailureLocked(CodeInvalidInput, "摘要条目文本为空", item, session)
			rec.Detail = map[string]string{"reason": "empty_text"}
			result.Rejected = append(result.Rejected, *rec)
			changed = true
			continue
		}
		item.Text = text

		eventAt := item.EventAt
		if eventAt.IsZero() {
			eventAt = in.GeneratedAt
		}
		if eventAt.IsZero() {
			eventAt = now
		}

		// Event-level idempotency: same session+item already contributed.
		if existing := s.findSourceRefLocked(in.SessionID, item.ItemID); existing != nil {
			result.Deduped = append(result.Deduped, DedupEvent{
				ItemID: item.ItemID, MemoryID: existing.ID,
				Fingerprint: existing.Fingerprint, Occurrences: existing.Occurrences,
				Idempotent: true,
			})
			result.Accepted++
			continue
		}

		fp := Fingerprint(item.Kind, item.Text)
		if mem := s.findFingerprintLocked(fp); mem != nil {
			s.attachOccurrenceLocked(mem, item, session, eventAt, now)
			result.Deduped = append(result.Deduped, DedupEvent{
				ItemID: item.ItemID, MemoryID: mem.ID, Fingerprint: fp,
				Occurrences: mem.Occurrences, Repeated: true,
			})
			result.Accepted++
			changed = true
			continue
		}

		// New statement: decide active memory vs conflict candidate.
		if conflict := s.detectConflictLocked(item); conflict != nil {
			candidate := s.newMemoryLocked(item, fp, StatusConflicted, session, eventAt, now)
			s.memories = append(s.memories, *candidate)
			s.appendHistoryLocked(HistoryEntry{
				Type: "memory_created", MemoryID: candidate.ID, Version: 1,
				Summary: "冲突候选摘要入库（待裁决）: " + candidate.Text,
				After:   snapshotMemory(candidate),
			})
			conflict.CandidateID = candidate.ID
			conflict.CandidateText = candidate.Text
			conflict.CandidateValue = item.Value
			conflict.CandidateSess = session.ID
			s.conflicts = append(s.conflicts, *conflict)
			s.appendHistoryLocked(HistoryEntry{
				Type: "conflict_opened", MemoryID: candidate.ID,
				Summary: fmt.Sprintf("主题 %s（%s）出现冲突摘要：%q vs %q", conflict.Topic, conflict.Kind, conflict.CanonicalText, candidate.Text),
			})
			result.ConflictIDs = append(result.ConflictIDs, conflict.ID)
			result.Created = append(result.Created, candidate.ID)
			result.Accepted++
			changed = true
			continue
		}

		mem := s.newMemoryLocked(item, fp, StatusActive, session, eventAt, now)
		s.memories = append(s.memories, *mem)
		s.appendHistoryLocked(HistoryEntry{
			Type: "memory_created", MemoryID: mem.ID, Version: 1,
			Summary: "新增长期记忆: " + mem.Text,
			After:   snapshotMemory(mem),
		})
		result.Created = append(result.Created, mem.ID)
		result.Accepted++
		changed = true
	}

	session.IngestCount++
	session.ItemCount += len(in.Items)

	if err := s.saveSessionsLocked(); err != nil {
		return nil, err
	}
	if changed {
		if err := s.saveMemoriesLocked(); err != nil {
			return nil, err
		}
		if err := s.saveConflictsLocked(); err != nil {
			return nil, err
		}
		if err := s.saveHistoryLocked(); err != nil {
			return nil, err
		}
		if err := s.saveFailuresLocked(); err != nil {
			return nil, err
		}
	}
	return result, nil
}

// sourceRefMatch is the memory that already carries a (session,item) ref.
type sourceRefMatch struct {
	ID          string
	Fingerprint string
	Occurrences int
}

func (s *Service) findSourceRefLocked(sessionID, itemID string) *sourceRefMatch {
	for i := range s.memories {
		m := &s.memories[i]
		for _, ref := range m.Sources {
			if ref.SessionID == sessionID && ref.ItemID == itemID {
				return &sourceRefMatch{ID: m.ID, Fingerprint: m.Fingerprint, Occurrences: m.Occurrences}
			}
		}
	}
	return nil
}

// findFingerprintLocked finds the best memory with the given fingerprint.
// Applied merges redirect to their canonical target so repeats after a merge
// keep accumulating on the surviving record.
func (s *Service) findFingerprintLocked(fp string) *Memory {
	var best *Memory
	bestRank := 99
	for i := range s.memories {
		m := &s.memories[i]
		if m.Fingerprint != fp {
			continue
		}
		rank := 3
		switch m.Status {
		case StatusActive:
			rank = 0
		case StatusConflicted:
			rank = 1
		case StatusSuperseded:
			rank = 2
		}
		if rank < bestRank {
			bestRank, best = rank, m
		}
	}
	if best != nil && best.Status == StatusMerged && best.MergedInto != "" {
		if target := s.findMemoryLocked(best.MergedInto); target != nil {
			return target
		}
	}
	return best
}

func (s *Service) attachOccurrenceLocked(m *Memory, item SummaryItem, session *Session, eventAt, now time.Time) {
	m.Sources = append(m.Sources, SourceRef{
		SessionID: session.ID, Source: session.Source, ItemID: item.ItemID, SeenAt: eventAt,
	})
	m.Occurrences++
	if eventAt.After(m.LastSeenAt) {
		m.LastSeenAt = eventAt
	}
	if item.DueAt != nil {
		due := *item.DueAt
		if m.ExpiresAt == nil || due.After(*m.ExpiresAt) {
			m.ExpiresAt = &due
		}
	}
	m.UpdatedAt = now
}

func (s *Service) newMemoryLocked(item SummaryItem, fp string, status MemoryStatus, session *Session, eventAt, now time.Time) *Memory {
	var expires *time.Time
	if item.Kind == KindTask && item.DueAt != nil {
		due := *item.DueAt
		expires = &due
	}
	return &Memory{
		ID:          nextID("mem", s.allMemoryIDsLocked()),
		Kind:        item.Kind,
		Text:        item.Text,
		Fingerprint: fp,
		Topic:       item.Topic,
		Value:       item.Value,
		Status:      status,
		Temporary:   item.Kind == KindTask,
		ExpiresAt:   expires,
		Sources: []SourceRef{{
			SessionID: session.ID, Source: session.Source, ItemID: item.ItemID, SeenAt: eventAt,
		}},
		Occurrences: 1,
		Version:     1,
		Tags:        append([]string(nil), item.Tags...),
		FirstSeenAt: eventAt,
		LastSeenAt:  eventAt,
		UpdatedAt:   now,
	}
}

// detectConflictLocked returns a new open Conflict when item contradicts the
// current active value for the same topic+kind. It returns nil otherwise.
func (s *Service) detectConflictLocked(item SummaryItem) *Conflict {
	for i := range s.memories {
		current := &s.memories[i]
		if current.Status != StatusActive || current.Kind != item.Kind {
			continue
		}
		if current.Topic == "" || current.Topic != item.Topic || current.Value == "" || item.Value == "" {
			continue
		}
		if current.Value == item.Value {
			return nil
		}
		now := s.clock()
		return &Conflict{
			ID:             nextID("conf", conflictIDs(s.conflicts)),
			Topic:          item.Topic,
			Kind:           item.Kind,
			Status:         "open",
			CanonicalID:    current.ID,
			CanonicalText:  current.Text,
			CanonicalValue: current.Value,
			OpenedAt:       now,
		}
	}
	return nil
}

func conflictIDs(records []Conflict) []string {
	ids := make([]string, 0, len(records))
	for _, c := range records {
		ids = append(ids, c.ID)
	}
	return ids
}
