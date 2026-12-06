package review

import "time"

// RuleState describes the lifecycle state of a review rule.
type RuleState string

const (
	// StateShadow means the rule lacks enough confirmed samples and only
	// observes: its findings are recorded as shadow comments, never posted.
	StateShadow RuleState = "shadow"
	// StateActive means the rule is enabled and posts review comments.
	StateActive RuleState = "active"
	// StateSuspended means the rule exceeded its false-positive budget and
	// was halted so false positives cannot accumulate indefinitely.
	StateSuspended RuleState = "suspended"
)

// RuleVersion is one immutable revision of a rule definition.
type RuleVersion struct {
	Version   int       `json:"version"`
	Pattern   string    `json:"pattern"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
	Note      string    `json:"note,omitempty"`
}

// EnableEvent records one rule enable/disable/suspend/rollback transition.
type EnableEvent struct {
	At      time.Time `json:"at"`
	From    RuleState `json:"from"`
	To      RuleState `json:"to"`
	Version int       `json:"version"`
	Reason  string    `json:"reason,omitempty"`
}

// IgnoreRecord stores why a rule (or one of its comments) was ignored.
type IgnoreRecord struct {
	At        time.Time `json:"at"`
	Reason    string    `json:"reason"`
	CommentID string    `json:"comment_id,omitempty"`
}

// Rule aggregates a review rule, its versions, stats and history.
type Rule struct {
	ID                string         `json:"id"`
	Name              string         `json:"name"`
	State             RuleState      `json:"state"`
	MinSamples        int            `json:"min_samples"`
	MaxFalsePositives int            `json:"max_false_positives"`
	ConfirmedSamples  int            `json:"confirmed_samples"`
	FalsePositives    int            `json:"false_positives"`
	Versions          []RuleVersion  `json:"versions"`
	History           []EnableEvent  `json:"history"`
	Ignores           []IgnoreRecord `json:"ignores"`
}

// CurrentVersion returns the active rule version.
func (r *Rule) CurrentVersion() RuleVersion { return r.Versions[len(r.Versions)-1] }

// CommentStatus is the feedback state of a review comment.
type CommentStatus string

const (
	StatusOpen          CommentStatus = "open"
	StatusConfirmed     CommentStatus = "confirmed"      // real defect
	StatusFalsePositive CommentStatus = "false_positive" // false alarm
	StatusFixed         CommentStatus = "fixed"
	StatusIgnored       CommentStatus = "ignored"
)

// Comment is a review comment produced by scanning code with a rule.
// RuleVersion is pinned at creation: after a rule rollback, processed
// comments keep the version they were created with.
type Comment struct {
	ID          string        `json:"id"`
	RuleID      string        `json:"rule_id"`
	RuleVersion int           `json:"rule_version"`
	Repo        string        `json:"repo"`
	File        string        `json:"file"`
	Line        int           `json:"line"`
	Body        string        `json:"body"`
	Shadow      bool          `json:"shadow"`
	Status      CommentStatus `json:"status"`
	FixID       string        `json:"fix_id,omitempty"`
	CreatedAt   time.Time     `json:"created_at"`
}

// Fix associates a code fix with the comment it resolves.
type Fix struct {
	ID        string    `json:"id"`
	CommentID string    `json:"comment_id"`
	RuleID    string    `json:"rule_id"`
	Patch     string    `json:"patch"`
	CreatedAt time.Time `json:"created_at"`
}

// AuditEntry makes queries reviewable: it records the evidence asked for
// and the repositories affected by the answer.
type AuditEntry struct {
	ID            string    `json:"id"`
	At            time.Time `json:"at"`
	Action        string    `json:"action"`
	Evidence      string    `json:"evidence"`
	AffectedRepos []string  `json:"affected_repos"`
}

// RerunJob re-evaluates code related to a rule after the rule was updated.
type RerunJob struct {
	ID        string    `json:"id"`
	RuleID    string    `json:"rule_id"`
	Version   int       `json:"version"`
	Repos     []string  `json:"repos"`
	CreatedAt time.Time `json:"created_at"`
}
