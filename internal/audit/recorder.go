// Package audit writes masking-failure and usage records to JSON files.
// Records carry only irreversible correlation hashes, never raw values.
package audit

import (
	"time"

	"memshield/internal/mask"
)

// UsageEvent records one caller action for the usage audit trail.
type UsageEvent struct {
	At        string `json:"at"`
	Caller    string `json:"caller"`
	Level     string `json:"level"`
	Action    string `json:"action"`
	MemoryRef string `json:"memory_ref"`
	Version   int    `json:"version"`
	Status    string `json:"status"`
}

// FailureEvent records one failed masking attempt. The raw value is never
// included; only field metadata and an irreversible value hash are retained.
type FailureEvent struct {
	At        string    `json:"at"`
	Caller    string    `json:"caller"`
	Level     string    `json:"level"`
	MemoryRef string    `json:"memory_ref"`
	Field     string    `json:"field"`
	Kind      mask.Kind `json:"kind"`
	Reason    string    `json:"reason"`
	ValueHash string    `json:"value_hash"`
	Version   int       `json:"version"`
	Status    string    `json:"status"`
}

// Recorder combines the two JSON audit files.
type Recorder struct {
	usage    *Sink[UsageEvent]
	failures *Sink[FailureEvent]
	now      func() time.Time
}

// NewRecorder opens (or creates) the usage and failure JSON files under dir.
func NewRecorder(dir string, now func() time.Time) (*Recorder, error) {
	usage, err := OpenSink[UsageEvent](dir + "/usage_audit.json")
	if err != nil {
		return nil, err
	}
	failures, err := OpenSink[FailureEvent](dir + "/mask_failures.json")
	if err != nil {
		return nil, err
	}
	return &Recorder{usage: usage, failures: failures, now: now}, nil
}

// Usage appends a usage audit event.
func (r *Recorder) Usage(caller mask.Caller, action, memoryRef string, version int, status string) {
	_ = r.usage.Append(UsageEvent{
		At:        r.now().UTC().Format(time.RFC3339Nano),
		Caller:    caller.ID,
		Level:     caller.Level.String(),
		Action:    action,
		MemoryRef: memoryRef,
		Version:   version,
		Status:    status,
	})
}

// Failure appends a masking-failure event.
func (r *Recorder) Failure(caller mask.Caller, memoryRef string, version int, fail mask.Failure, valueHash string) {
	_ = r.failures.Append(FailureEvent{
		At:        r.now().UTC().Format(time.RFC3339Nano),
		Caller:    caller.ID,
		Level:     caller.Level.String(),
		MemoryRef: memoryRef,
		Field:     fail.Field,
		Kind:      fail.Kind,
		Reason:    fail.Reason,
		ValueHash: valueHash,
		Version:   version,
		Status:    "masking_failed",
	})
}

// UsageEvents returns all usage records.
func (r *Recorder) UsageEvents() []UsageEvent { return r.usage.All() }

// FailureEvents returns all masking-failure records.
func (r *Recorder) FailureEvents() []FailureEvent { return r.failures.All() }

// ScrubUsage strips caller identity from usage events tied to memoryRef while
// retaining the irreversible memory hash, action, version and status. The
// wiped per-memory key means the retained hash cannot be linked again.
func (r *Recorder) ScrubUsage(memoryRef string) error {
	events := r.usage.All()
	for i := range events {
		if events[i].MemoryRef == memoryRef {
			events[i].Caller = ""
			events[i].Status = "deleted"
		}
	}
	return r.usage.Rewrite(events)
}

// ScrubFailures strips associative fields from failure events tied to
// memoryRef. It retains the irreversible memory and value hashes, the field
// kind, processing status and version; caller identity, field name and the
// concrete reason are replaced with generic content.
func (r *Recorder) ScrubFailures(memoryRef string) error {
	events := r.failures.All()
	for i := range events {
		if events[i].MemoryRef == memoryRef {
			events[i].Caller = ""
			events[i].Field = ""
			events[i].Reason = "association removed after memory deletion"
			events[i].Status = "deleted"
		}
	}
	return r.failures.Rewrite(events)
}
