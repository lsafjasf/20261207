package rebuild

import (
	"fmt"
	"sort"
	"time"
)

// CheckSession verifies one session's messages, branches,
// attachment references and summary version, attributing every
// finding to the given source.
func CheckSession(id string, d *SessionData, src Source) []Finding {
	var out []Finding
	add := func(kind, ref, detail string) {
		out = append(out, Finding{Kind: kind, SessionID: id, Ref: ref, Detail: detail, Source: src})
	}

	msgByID := map[string]Message{}
	for _, m := range d.Messages {
		if m.Deleted {
			continue
		}
		msgByID[m.ID] = m
		if m.ParentID != "" {
			if _, ok := parentLookup(d, m.ParentID); !ok {
				add("missing_message", m.ParentID,
					fmt.Sprintf("message %s references missing parent %s", m.ID, m.ParentID))
			}
		}
	}

	branchByID := map[string]Branch{}
	for _, b := range d.Branches {
		branchByID[b.ID] = b
		for _, mid := range b.MessageIDs {
			if _, ok := msgByID[mid]; !ok {
				add("missing_message", mid,
					fmt.Sprintf("branch %s lists message %s which is absent or deleted", b.ID, mid))
			}
		}
	}
	for _, m := range d.Messages {
		if m.Deleted {
			continue
		}
		if _, ok := branchByID[m.BranchID]; !ok {
			add("missing_branch", m.BranchID,
				fmt.Sprintf("message %s belongs to unknown branch %s", m.ID, m.BranchID))
		}
	}

	for _, a := range d.Attachments {
		if a.RefCount <= 0 {
			add("dangling_attachment", a.ID, "attachment has no live references")
		}
	}

	if d.Summary.SessionID != "" && d.Summary.SessionID != id {
		add("summary_version_mismatch", d.Summary.SessionID,
			fmt.Sprintf("summary belongs to %s, expected %s", d.Summary.SessionID, id))
	}
	if d.Summary.Version < 0 {
		add("summary_version_mismatch", id,
			fmt.Sprintf("summary version %d is invalid", d.Summary.Version))
	}
	return out
}

func parentLookup(d *SessionData, id string) (Message, bool) {
	for _, m := range d.Messages {
		if m.ID == id && !m.Deleted {
			return m, true
		}
	}
	return Message{}, false
}

// BuildManifest scans every session in the store plus any extra
// sources (e.g. the local mock) and produces the rebuild manifest.
func BuildManifest(s *Store, extra ...SourcedSession) (*Manifest, error) {
	ids, err := s.SessionIDs()
	if err != nil {
		return nil, err
	}
	m := &Manifest{
		ID:        fmt.Sprintf("manifest-%d", time.Now().UnixNano()),
		CreatedAt: time.Now().UTC(),
	}
	src := Source{Kind: "store", Name: s.dir}
	bySession := map[string][]Finding{}
	for _, id := range ids {
		d, err := s.LoadSession(id)
		if err != nil {
			return nil, fmt.Errorf("load session %s: %w", id, err)
		}
		m.SessionsTotal++
		m.MessagesTotal += len(d.Messages)
		for _, f := range CheckSession(id, d, src) {
			m.Findings = append(m.Findings, f)
			bySession[f.SessionID] = append(bySession[f.SessionID], f)
		}
	}
	for _, es := range extra {
		m.SessionsTotal++
		m.MessagesTotal += len(es.Data.Messages)
		for _, f := range CheckSession(es.ID, es.Data, es.Source) {
			m.Findings = append(m.Findings, f)
			bySession[f.SessionID] = append(bySession[f.SessionID], f)
		}
	}
	for sid, fs := range bySession {
		m.AffectedSessions = append(m.AffectedSessions, AffectedSession{SessionID: sid, Findings: fs})
	}
	sort.Slice(m.AffectedSessions, func(i, j int) bool {
		return m.AffectedSessions[i].SessionID < m.AffectedSessions[j].SessionID
	})
	return m, nil
}

// SourcedSession couples session data with its origin.
type SourcedSession struct {
	ID     string
	Data   *SessionData
	Source Source
}
