package domain

import "time"

type ReviewEvent struct {
	ID                      string         `json:"id"`
	AnswerID                string         `json:"answer_id"`
	SentenceID              string         `json:"sentence_id"`
	Action                  string         `json:"action"`
	Actor                   string         `json:"actor"`
	Reason                  string         `json:"reason"`
	BeforeStatus            SentenceStatus `json:"before_status"`
	AfterStatus             SentenceStatus `json:"after_status"`
	AutoRejectedSentenceIDs []string       `json:"auto_rejected_sentence_ids,omitempty"`
	At                      time.Time      `json:"at"`
}

type BindingRef struct {
	SentenceID string `json:"sentence_id"`
	MemoryID   string `json:"memory_id"`
	SourceID   string `json:"source_id"`
	Reason     string `json:"reason"`
}

type DedupeReport struct {
	SentencesBefore    int          `json:"sentences_before"`
	SentencesAfter     int          `json:"sentences_after"`
	BindingsBefore     int          `json:"bindings_before"`
	BindingsAfter      int          `json:"bindings_after"`
	RemovedSentenceIDs []string     `json:"removed_sentence_ids,omitempty"`
	RemovedBindings    []BindingRef `json:"removed_bindings,omitempty"`
}

// Archive is an immutable, deduplicated copy of an answer taken before it is
// deleted, invalidated, or regenerated. It keeps the old text and the lease
// that was in force at that moment.
type Archive struct {
	ID          string       `json:"id"`
	AnswerID    string       `json:"answer_id"`
	Revision    int          `json:"revision"`
	Reason      string       `json:"reason"`
	Caller      string       `json:"caller"`
	ArchivedAt  time.Time    `json:"archived_at"`
	LeaseID     string       `json:"lease_id,omitempty"`
	LeaseHolder string       `json:"lease_holder,omitempty"`
	LeaseStatus string       `json:"lease_status,omitempty"`
	Answer      Answer       `json:"answer"`
	Dedupe      DedupeReport `json:"dedupe"`
}

// RegenerationRun records a sentence rewrite after its source disappeared. The
// original caller, processing state, and lease ID are kept even when the
// operation was requested by a different administrator.
type RegenerationRun struct {
	ID                  string          `json:"id"`
	AnswerID            string          `json:"answer_id"`
	SentenceID          string          `json:"sentence_id"`
	SourceID            string          `json:"source_id"`
	Reason              string          `json:"reason"`
	OldText             string          `json:"old_text"`
	NewText             string          `json:"new_text"`
	OldProcessingState  ProcessingState `json:"old_processing_state"`
	NewProcessingState  ProcessingState `json:"new_processing_state"`
	Caller              string          `json:"caller"`
	RequestedBy         string          `json:"requested_by"`
	LeaseID             string          `json:"lease_id"`
	LeaseHolder         string          `json:"lease_holder"`
	LeaseStatus         string          `json:"lease_status"`
	LeaseExpiresAt      time.Time       `json:"lease_expires_at"`
	MemoryIDs           []string        `json:"memory_ids"`
	ReplacementMemoryID string          `json:"replacement_memory_id,omitempty"`
	ConflictDetected    bool            `json:"conflict_detected"`
	Status              string          `json:"status"`
	At                  time.Time       `json:"at"`
}

type AuditEvent struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	Actor   string         `json:"actor"`
	Subject string         `json:"subject"`
	Action  string         `json:"action"`
	Reason  string         `json:"reason"`
	At      time.Time      `json:"at"`
	Details map[string]any `json:"details,omitempty"`
}

type State struct {
	SchemaVersion string             `json:"schema_version"`
	Sources       []*Source          `json:"sources"`
	Memories      []*Memory          `json:"memories"`
	Answers       []*Answer          `json:"answers"`
	Leases        []*Lease           `json:"leases"`
	Archives      []*Archive         `json:"archives"`
	Regenerations []*RegenerationRun `json:"regenerations"`
	Reviews       []*ReviewEvent     `json:"reviews"`
	Audit         []*AuditEvent      `json:"audit"`
	Counters      map[string]int     `json:"counters"`
}

func (s *State) Source(id string) *Source {
	for _, v := range s.Sources {
		if v.ID == id {
			return v
		}
	}
	return nil
}

func (s *State) Memory(id string) *Memory {
	for _, v := range s.Memories {
		if v.ID == id {
			return v
		}
	}
	return nil
}

func (s *State) Answer(id string) *Answer {
	for _, v := range s.Answers {
		if v.ID == id {
			return v
		}
	}
	return nil
}

func (s *State) Lease(id string) *Lease {
	for _, v := range s.Leases {
		if v.ID == id {
			return v
		}
	}
	return nil
}
