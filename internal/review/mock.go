package review

import (
	"fmt"
	"strings"
)

// Finding is one raw match produced by a Reviewer.
type Finding struct {
	Line    int
	Snippet string
}

// Reviewer scans code and constructs review comments. The service uses a
// local mock so behavior is deterministic and needs no external calls.
type Reviewer interface {
	Find(rule RuleVersion, file string, lines []string) []Finding
	Body(rule RuleVersion, f Finding) string
}

// MockReviewer is the local stand-in reviewer: it matches the rule
// pattern as a substring per line and renders a deterministic body.
type MockReviewer struct{}

func (MockReviewer) Find(rule RuleVersion, file string, lines []string) []Finding {
	var out []Finding
	for i, ln := range lines {
		if rule.Pattern != "" && strings.Contains(ln, rule.Pattern) {
			out = append(out, Finding{Line: i + 1, Snippet: strings.TrimSpace(ln)})
		}
	}
	return out
}

func (MockReviewer) Body(rule RuleVersion, f Finding) string {
	return fmt.Sprintf("[mock-review v%d] %s (matched %q at line %d: %s)",
		rule.Version, rule.Message, rule.Pattern, f.Line, f.Snippet)
}

// ScanRequest submits code from one repository file for review.
type ScanRequest struct {
	Repo  string   `json:"repo"`
	File  string   `json:"file"`
	Lines []string `json:"lines"`
}

// Scan runs every non-suspended rule over the submitted code. Active
// rules produce posted comments; shadow rules produce shadow comments
// that are recorded for observation but never posted. Suspended rules
// are skipped entirely so false positives stop accumulating.
func (s *Service) Scan(req ScanRequest, rv Reviewer) ([]Comment, error) {
	var created []Comment
	err := s.store.Update(func(d *Data) error {
		for _, rule := range d.Rules {
			if rule.State == StateSuspended {
				continue
			}
			ver := rule.CurrentVersion()
			for _, f := range rv.Find(ver, req.File, req.Lines) {
				c := &Comment{
					ID:          newID(),
					RuleID:      rule.ID,
					RuleVersion: ver.Version,
					Repo:        req.Repo,
					File:        req.File,
					Line:        f.Line,
					Body:        rv.Body(ver, f),
					Shadow:      rule.State == StateShadow,
					Status:      StatusOpen,
					CreatedAt:   s.now(),
				}
				d.Comments[c.ID] = c
				created = append(created, *c)
			}
		}
		return nil
	})
	return created, err
}
