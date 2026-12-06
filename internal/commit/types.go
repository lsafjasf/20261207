// Package commit implements the commit-message management domain:
// fact-based change summaries, segment-editable message proposals with
// human version history, review records, and traceable merged commits.
package commit

import "time"

// TestStatus is the real, evidence-based outcome of one test suite.
// Unknown tests may never be reported as passing.
type TestStatus string

const (
	// TestUnknown means the suite was never executed; its result is unknown.
	TestUnknown TestStatus = "unknown"
	// TestPassed means the suite ran and passed.
	TestPassed TestStatus = "passed"
	// TestFailed means the suite ran and failed.
	TestFailed TestStatus = "failed"
	// TestSkipped means the suite was intentionally not run for this change.
	TestSkipped TestStatus = "skipped"
)

func (s TestStatus) Valid() bool {
	switch s {
	case TestUnknown, TestPassed, TestFailed, TestSkipped:
		return true
	}
	return false
}

// ChangeUnit is a real, locally observed change fact: the file touched,
// what kind of change it was, and the test evidence associated with it.
// Nothing here is invented; it comes from the local mock summary source.
type ChangeUnit struct {
	ID         string     `json:"id"`
	Path       string     `json:"path"`
	ChangeType string     `json:"changeType"`
	Summary    string     `json:"summary"`
	Tasks      []string   `json:"tasks,omitempty"`
	TestName   string     `json:"testName,omitempty"`
	TestStatus TestStatus `json:"testStatus"`
	Source     string     `json:"source"`
	ObservedAt time.Time  `json:"observedAt"`
}

// Candidate is a generated commit-message candidate for one or more
// change units. It never claims a test passed unless the unit evidence
// shows a real passed run.
type Candidate struct {
	ID          string      `json:"id"`
	Summary     string      `json:"summary"`
	Body        string      `json:"body"`
	ChangeUnit  []string    `json:"changeUnitIds"`
	TestClaims  []TestClaim `json:"testClaims"`
	GeneratedAt time.Time   `json:"generatedAt"`
	Source      string      `json:"source"`
}

// TestClaim is one factual statement about a test. Reported mirrors the
// real status; generated content keeps unknown tests as unknown.
type TestClaim struct {
	TestName string     `json:"testName"`
	Status   TestStatus `json:"status"`
	Evidence string     `json:"evidence,omitempty"`
}

// Segment is one independently editable block of a message proposal.
type Segment struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Body  string `json:"body"`
}

// SegmentVersion is an immutable snapshot of a segment. Human edits keep
// the previous value in this history rather than overwriting it.
type SegmentVersion struct {
	Version   int       `json:"version"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	EditedBy  string    `json:"editedBy,omitempty"`
	Manual    bool      `json:"manual"`
	CreatedAt time.Time `json:"createdAt"`
}

// SegmentState tracks one segment's current value and its full history.
type SegmentState struct {
	Key      string           `json:"key"`
	Current  SegmentVersion   `json:"current"`
	Versions []SegmentVersion `json:"versions"`
}

// ReviewStatus is the state of a human review record.
type ReviewStatus string

const (
	ReviewPending  ReviewStatus = "pending"
	ReviewApproved ReviewStatus = "approved"
	ReviewRejected ReviewStatus = "rejected"
	ReviewArchived ReviewStatus = "archived"
)

// ReviewRecord captures a human decision on a proposal. Prior values are
// preserved as an append-only trail instead of being replaced.
type ReviewRecord struct {
	At        time.Time    `json:"at"`
	Reviewer  string       `json:"reviewer"`
	From      ReviewStatus `json:"from"`
	To        ReviewStatus `json:"to"`
	Comment   string       `json:"comment,omitempty"`
	ProposalV int          `json:"proposalVersion"`
}

// ProposalStatus is the lifecycle state of a message proposal.
type ProposalStatus string

const (
	ProposalDraft     ProposalStatus = "draft"
	ProposalSubmitted ProposalStatus = "submitted"
	ProposalMerged    ProposalStatus = "merged"
	ProposalArchived  ProposalStatus = "archived"
)

// Proposal is a segment-editable commit message assembled from candidates.
type Proposal struct {
	ID           string                   `json:"id"`
	Status       ProposalStatus           `json:"status"`
	Segments     map[string]*SegmentState `json:"segments"`
	SegmentOrder []string                 `json:"segmentOrder"`
	CandidateIDs []string                 `json:"candidateIds"`
	Review       ReviewStatus             `json:"review"`
	ReviewTrail  []ReviewRecord           `json:"reviewTrail"`
	Version      int                      `json:"version"`
	CreatedAt    time.Time                `json:"createdAt"`
	UpdatedAt    time.Time                `json:"updatedAt"`
	MergedCommit string                   `json:"mergedCommitId,omitempty"`
}

// MergedCommit is the result of combining proposals. It keeps a
// provenance link back to every source proposal and preserves the human
// edits that produced each segment.
type MergedCommit struct {
	ID         string         `json:"id"`
	Subject    string         `json:"subject"`
	Body       string         `json:"body"`
	Sources    []CommitSource `json:"sources"`
	Segments   []Segment      `json:"segments"`
	TestClaims []TestClaim    `json:"testClaims"`
	MergedAt   time.Time      `json:"mergedAt"`
}

// CommitSource records where a merged commit came from.
type CommitSource struct {
	ProposalID      string   `json:"proposalId"`
	ProposalVersion int      `json:"proposalVersion"`
	ChangeUnitIDs   []string `json:"changeUnitIds"`
	CandidateIDs    []string `json:"candidateIds"`
}

// ArchiveFile is the on-disk JSON document for archived human versions
// and review records. Old values are kept verbatim.
type ArchiveFile struct {
	Proposals     []Proposal     `json:"proposals"`
	MergedCommits []MergedCommit `json:"mergedCommits"`
	ArchivedAt    time.Time      `json:"archivedAt"`
}
