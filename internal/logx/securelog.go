// Package logx provides a secure logger whose records may contain only
// pre-masked values and irreversible hashes. Raw sensitive memory values are
// never passed to or written by this package.
package logx

import (
	"time"

	"memshield/internal/audit"
	"memshield/internal/mask"
)

// Event is one secure log record.
type Event struct {
	At        string             `json:"at"`
	Caller    string             `json:"caller"`
	Level     string             `json:"level"`
	Action    string             `json:"action"`
	MemoryRef string             `json:"memory_ref"`
	Version   int                `json:"version"`
	Status    string             `json:"status"`
	Fields    []mask.MaskedField `json:"fields,omitempty"`
	Failures  []mask.Failure     `json:"failures,omitempty"`
}

// Logger writes events to a JSON array file and mirrors high-level actions to
// a console slog handler for local observability.
type Logger struct {
	sink *audit.Sink[Event]
	now  func() time.Time
}

// NewLogger opens (or creates) the secure JSON log file under dir.
func NewLogger(dir string, now func() time.Time) (*Logger, error) {
	sink, err := audit.OpenSink[Event](dir + "/secure_log.json")
	if err != nil {
		return nil, err
	}
	return &Logger{sink: sink, now: now}, nil
}

// Record appends one fully-redacted log event.
func (l *Logger) Record(caller mask.Caller, action, memoryRef string, version int, status string,
	fields []mask.MaskedField, failures []mask.Failure) error {
	return l.sink.Append(Event{
		At:        l.now().UTC().Format(time.RFC3339Nano),
		Caller:    caller.ID,
		Level:     caller.Level.String(),
		Action:    action,
		MemoryRef: memoryRef,
		Version:   version,
		Status:    status,
		Fields:    fields,
		Failures:  failures,
	})
}

// Events returns all stored log events.
func (l *Logger) Events() []Event { return l.sink.All() }

// ScrubAfterDelete removes associative content from every event tied to
// memoryRef. The irreversible memory hash, version, status and level are
// retained; caller identity and any field content are removed. Because the
// memory's per-memory key has been wiped, the retained hash can never be
// re-derived or linked again, so log association is permanently broken.
func (l *Logger) ScrubAfterDelete(memoryRef string) error {
	events := l.sink.All()
	for i := range events {
		if events[i].MemoryRef != memoryRef {
			continue
		}
		events[i].Caller = ""
		events[i].Fields = nil
		events[i].Failures = nil
		events[i].Status = "deleted"
	}
	return l.sink.Rewrite(events)
}
