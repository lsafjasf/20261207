package review

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"time"
)

var (
	ErrRuleNotFound     = errors.New("rule not found")
	ErrCommentNotFound  = errors.New("comment not found")
	ErrNotEnoughSamples = errors.New("not enough confirmed samples to enable rule")
	ErrSuspended        = errors.New("rule suspended: false-positive budget exhausted")
)

// Service implements the review-rule lifecycle on top of a Store.
type Service struct {
	store *Store
	now   func() time.Time
}

func NewService(store *Store) *Service {
	return &Service{store: store, now: time.Now}
}

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// CreateRule registers a rule. Rules always start in shadow mode so
// suggestions are based on real defects observed before enablement.
func (s *Service) CreateRule(name, pattern, message string, minSamples, maxFalsePositives int) (*Rule, error) {
	if minSamples <= 0 {
		minSamples = 1
	}
	if maxFalsePositives <= 0 {
		maxFalsePositives = 10
	}
	rule := &Rule{
		ID:                newID(),
		Name:              name,
		State:             StateShadow,
		MinSamples:        minSamples,
		MaxFalsePositives: maxFalsePositives,
		Versions: []RuleVersion{{
			Version:   1,
			Pattern:   pattern,
			Message:   message,
			CreatedAt: s.now(),
		}},
		History: []EnableEvent{{
			At: s.now(), From: "", To: StateShadow, Version: 1,
			Reason: "new rules shadow-observe until enough real-defect samples",
		}},
	}
	err := s.store.Update(func(d *Data) error {
		d.Rules[rule.ID] = rule
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rule, nil
}

// EnableRule promotes a shadow rule to active. It refuses while confirmed
// real-defect samples are below the rule's threshold.
func (s *Service) EnableRule(ruleID string) error {
	return s.store.Update(func(d *Data) error {
		rule, ok := d.Rules[ruleID]
		if !ok {
			return ErrRuleNotFound
		}
		if rule.State == StateActive {
			return nil
		}
		if rule.ConfirmedSamples < rule.MinSamples {
			return fmt.Errorf("%w: have %d, need %d",
				ErrNotEnoughSamples, rule.ConfirmedSamples, rule.MinSamples)
		}
		rule.History = append(rule.History, EnableEvent{
			At: s.now(), From: rule.State, To: StateActive,
			Version: rule.CurrentVersion().Version,
		})
		rule.State = StateActive
		return nil
	})
}

// UpdateRule appends a new rule version and schedules a rerun over every
// repository the rule has previously commented on.
func (s *Service) UpdateRule(ruleID, pattern, message, note string) (*RuleVersion, error) {
	var ver RuleVersion
	err := s.store.Update(func(d *Data) error {
		rule, ok := d.Rules[ruleID]
		if !ok {
			return ErrRuleNotFound
		}
		ver = RuleVersion{
			Version:   rule.CurrentVersion().Version + 1,
			Pattern:   pattern,
			Message:   message,
			CreatedAt: s.now(),
			Note:      note,
		}
		rule.Versions = append(rule.Versions, ver)
		repos := reposOfRule(d, ruleID)
		if len(repos) > 0 {
			d.Reruns = append(d.Reruns, RerunJob{
				ID: newID(), RuleID: ruleID, Version: ver.Version,
				Repos: repos, CreatedAt: s.now(),
			})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &ver, nil
}

// RollbackRule reverts the rule to an earlier version by appending a new
// version that restores its definition. Comments already processed keep
// the version they were created with.
func (s *Service) RollbackRule(ruleID string, toVersion int) (*RuleVersion, error) {
	var ver RuleVersion
	err := s.store.Update(func(d *Data) error {
		rule, ok := d.Rules[ruleID]
		if !ok {
			return ErrRuleNotFound
		}
		var target *RuleVersion
		for i := range rule.Versions {
			if rule.Versions[i].Version == toVersion {
				target = &rule.Versions[i]
				break
			}
		}
		if target == nil {
			return fmt.Errorf("rule version %d not found", toVersion)
		}
		ver = RuleVersion{
			Version:   rule.CurrentVersion().Version + 1,
			Pattern:   target.Pattern,
			Message:   target.Message,
			CreatedAt: s.now(),
			Note:      fmt.Sprintf("rollback to v%d", toVersion),
		}
		rule.Versions = append(rule.Versions, ver)
		rule.History = append(rule.History, EnableEvent{
			At: s.now(), From: rule.State, To: rule.State,
			Version: ver.Version, Reason: ver.Note,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &ver, nil
}

// IgnoreRule records an ignore reason on the rule, optionally tied to a
// specific comment which is then marked ignored.
func (s *Service) IgnoreRule(ruleID, commentID, reason string) error {
	return s.store.Update(func(d *Data) error {
		rule, ok := d.Rules[ruleID]
		if !ok {
			return ErrRuleNotFound
		}
		rule.Ignores = append(rule.Ignores, IgnoreRecord{
			At: s.now(), Reason: reason, CommentID: commentID,
		})
		if commentID != "" {
			c, ok := d.Comments[commentID]
			if !ok {
				return ErrCommentNotFound
			}
			c.Status = StatusIgnored
		}
		return nil
	})
}

// RecordFeedback marks a comment as a confirmed real defect or a false
// positive. Confirmations feed the sample counter that gates enablement;
// false positives are capped: once the budget is exceeded the rule is
// suspended so false alarms cannot accumulate indefinitely.
func (s *Service) RecordFeedback(commentID string, confirmed bool) error {
	return s.store.Update(func(d *Data) error {
		c, ok := d.Comments[commentID]
		if !ok {
			return ErrCommentNotFound
		}
		rule, ok := d.Rules[c.RuleID]
		if !ok {
			return ErrRuleNotFound
		}
		if confirmed {
			c.Status = StatusConfirmed
			rule.ConfirmedSamples++
		} else {
			c.Status = StatusFalsePositive
			rule.FalsePositives++
			if rule.FalsePositives > rule.MaxFalsePositives && rule.State != StateSuspended {
				rule.History = append(rule.History, EnableEvent{
					At: s.now(), From: rule.State, To: StateSuspended,
					Version: rule.CurrentVersion().Version,
					Reason:  fmt.Sprintf("false positives %d exceed budget %d", rule.FalsePositives, rule.MaxFalsePositives),
				})
				rule.State = StateSuspended
			}
		}
		return nil
	})
}

// AttachFix associates a fix with a comment and marks the comment fixed.
func (s *Service) AttachFix(commentID, patch string) (*Fix, error) {
	fix := &Fix{ID: newID(), CommentID: commentID, Patch: patch, CreatedAt: s.now()}
	err := s.store.Update(func(d *Data) error {
		c, ok := d.Comments[commentID]
		if !ok {
			return ErrCommentNotFound
		}
		fix.RuleID = c.RuleID
		c.Status = StatusFixed
		c.FixID = fix.ID
		d.Fixes[fix.ID] = fix
		return nil
	})
	if err != nil {
		return nil, err
	}
	return fix, nil
}

// QueryComments returns comments filtered by rule and/or repo, and records
// a reviewable audit entry with the query evidence and affected repos.
func (s *Service) QueryComments(ruleID, repo string) ([]Comment, error) {
	var out []Comment
	err := s.store.Update(func(d *Data) error {
		repoSet := map[string]bool{}
		for _, c := range d.Comments {
			if ruleID != "" && c.RuleID != ruleID {
				continue
			}
			if repo != "" && c.Repo != repo {
				continue
			}
			out = append(out, *c)
			repoSet[c.Repo] = true
		}
		sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
		repos := make([]string, 0, len(repoSet))
		for r := range repoSet {
			repos = append(repos, r)
		}
		sort.Strings(repos)
		d.Audit = append(d.Audit, AuditEntry{
			ID:            newID(),
			At:            s.now(),
			Action:        "query_comments",
			Evidence:      fmt.Sprintf("rule_id=%q repo=%q matched=%d", ruleID, repo, len(out)),
			AffectedRepos: repos,
		})
		return nil
	})
	return out, err
}

// GetRule returns a copy of a rule including history and ignores.
func (s *Service) GetRule(ruleID string) (*Rule, error) {
	var rule Rule
	var found bool
	s.store.View(func(d *Data) {
		if r, ok := d.Rules[ruleID]; ok {
			rule = *r
			found = true
		}
	})
	if !found {
		return nil, ErrRuleNotFound
	}
	return &rule, nil
}

// AuditLog returns all recorded audit entries.
func (s *Service) AuditLog() []AuditEntry {
	var out []AuditEntry
	s.store.View(func(d *Data) { out = append(out, d.Audit...) })
	return out
}

// RerunJobs returns pending rerun jobs, newest last.
func (s *Service) RerunJobs() []RerunJob {
	var out []RerunJob
	s.store.View(func(d *Data) { out = append(out, d.Reruns...) })
	return out
}

func reposOfRule(d *Data, ruleID string) []string {
	set := map[string]bool{}
	for _, c := range d.Comments {
		if c.RuleID == ruleID {
			set[c.Repo] = true
		}
	}
	repos := make([]string, 0, len(set))
	for r := range set {
		repos = append(repos, r)
	}
	sort.Strings(repos)
	return repos
}
