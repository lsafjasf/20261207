package rebuild

import "fmt"

// MockSource replays sessions locally, including deliberately
// incomplete branches, so the manifest builder and checker can be
// exercised without a production backend.
type MockSource struct {
	Name     string
	Sessions map[string]*SessionData
}

// NewMockSource builds a mock that replays one healthy session and
// one session with an incomplete branch (a branch referencing
// messages that never arrive) plus a dangling attachment.
func NewMockSource() *MockSource {
	incomplete := &SessionData{
		Messages: []Message{
			{ID: "mm-1", SessionID: "mock-incomplete", BranchID: "mb-1"},
		},
		Branches: []Branch{
			{ID: "mb-1", SessionID: "mock-incomplete", MessageIDs: []string{"mm-1", "mm-lost"}},
			{ID: "mb-ghost", SessionID: "mock-incomplete", MessageIDs: []string{}},
		},
		Attachments: []Attachment{
			{ID: "att-orphan", RefCount: 0},
		},
		Summary: Summary{SessionID: "mock-incomplete", Version: 1},
	}
	healthy := &SessionData{
		Messages: []Message{
			{ID: "hm-1", SessionID: "mock-healthy", BranchID: "hb-1"},
			{ID: "hm-2", SessionID: "mock-healthy", BranchID: "hb-1", ParentID: "hm-1"},
		},
		Branches: []Branch{
			{ID: "hb-1", SessionID: "mock-healthy", MessageIDs: []string{"hm-1", "hm-2"}},
		},
		Attachments: []Attachment{
			{ID: "att-1", RefCount: 2},
		},
		Summary: Summary{SessionID: "mock-healthy", Version: 3},
	}
	return &MockSource{
		Name: "local-mock",
		Sessions: map[string]*SessionData{
			"mock-incomplete": incomplete,
			"mock-healthy":    healthy,
		},
	}
}

// Replay returns every mocked session as a SourcedSession so the
// manifest can attribute findings to this mock origin.
func (m *MockSource) Replay() []SourcedSession {
	src := Source{Kind: "mock", Name: m.Name}
	out := make([]SourcedSession, 0, len(m.Sessions))
	for id, d := range m.Sessions {
		out = append(out, SourcedSession{ID: id, Data: d, Source: src})
	}
	return out
}

// IncompleteBranches lists mock branches whose message references
// cannot be fully replayed.
func (m *MockSource) IncompleteBranches() []string {
	var out []string
	for id, d := range m.Sessions {
		live := map[string]bool{}
		for _, msg := range d.Messages {
			if !msg.Deleted {
				live[msg.ID] = true
			}
		}
		for _, b := range d.Branches {
			for _, mid := range b.MessageIDs {
				if !live[mid] {
					out = append(out, fmt.Sprintf("%s/%s (missing %s)", id, b.ID, mid))
				}
			}
		}
	}
	return out
}
