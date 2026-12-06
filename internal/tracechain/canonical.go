package tracechain

import (
	"strings"
	"time"
)

const (
	ToolName          = "tracechain/1.0 (Go 1.24 standard library only)"
	SchemaSummary     = "tracechain.summary/v1"
	SchemaReplay      = "tracechain.replay/v1"
	SchemaAnomalies   = "tracechain.anomalies/v1"
	SchemaIdentifiers = "tracechain.identifiers/v1"

	DatasetID = "mock-trace-uid4-0051"

	// BaseTime is the fixed logical clock origin used by every rendered
	// offset. The mock dataset is anchored at 2026-12-07T01:00:00Z so the
	// replay is deterministic and independent of wall-clock time.
	BaseTime = "2026-12-07T01:00:00.000Z"
)

var baseClock = time.Date(2026, time.December, 7, 1, 0, 0, 0, time.UTC)

var zeroClock = time.Time{}

// CanonicalID lowers the raw identifier namespace. The mock intentionally
// mixes upper-case raw ids (TRACE-ORDER-01 / SPAN-CALL-B) with canonical
// lower-case ids; every identity link is resolved through this mapping so
// case variants of the same id merge and reference resolution works.
func CanonicalID(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

// ParseTimestamp parses an RFC3339 timestamp. It returns an error for the
// deliberately malformed fragment timestamp ("2026-12-07 09:00:00"), which
// must be retained verbatim rather than guessed.
func ParseTimestamp(value string) (time.Time, error) {
	return time.Parse(time.RFC3339, value)
}

// MustParseTimestamp is used for records that have already been validated as
// RFC3339 during ingestion.
func MustParseTimestamp(value string) time.Time {
	t, err := ParseTimestamp(value)
	if err != nil {
		panic("tracechain: invalid RFC3339 timestamp " + value)
	}
	return t
}

// FormatTimestamp renders a time the same way the mock strings look:
// RFC3339 with trailing zeros in the fractional part removed. Values on a
// whole second render without a fraction (01:00:01Z), 50ms renders .05Z and
// 100ms renders .1Z.
func FormatTimestamp(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.999Z")
}

// OffsetMs returns the offset of t from the fixed base clock in milliseconds.
func OffsetMs(t time.Time) int64 {
	return t.UTC().Sub(baseClock).Milliseconds()
}
