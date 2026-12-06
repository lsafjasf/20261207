package mock

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"memoryd/internal/model"
)

// Source is a deterministic local mock. It never performs network I/O.
type Source struct{}

func New() *Source { return &Source{} }

// ExpiredSummary returns the replacement for a summary whose stored backup
// content has expired. The value is stable for the same id and version.
func (s *Source) ExpiredSummary(id string, version int, now time.Time) model.ExpiredSummary {
	seed := sha256.Sum256([]byte(fmt.Sprintf("%s|%d", id, version)))
	content := fmt.Sprintf(
		"expired summary %s v%d resolved from local mock; digest=%x",
		id, version, seed[:6],
	)
	return model.ExpiredSummary{
		ID:        id,
		Content:   content,
		Version:   version,
		ExpiredAt: now.Add(-48 * time.Hour).UTC(),
		Source:    "local-mock",
		FetchedAt: now.UTC(),
	}
}

func SummaryIsExpired(m model.Memory, now time.Time) bool {
	if m.Kind != "summary" {
		return false
	}
	if m.Expired {
		return true
	}
	if strings.TrimSpace(m.Content) == "" {
		return true
	}
	return m.ExpiredAt != nil && !m.ExpiredAt.After(now)
}
