package commit

import (
	"fmt"
	"sort"
	"strings"
)

// Merge combines one or more approved proposals into a single merged
// commit. Every source proposal, its candidate and change-unit IDs, and
// the human-edited segment values are retained for traceability.
func (s *Service) Merge(proposalIDs []string) (*MergedCommit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(proposalIDs) == 0 {
		return nil, ErrNoSources
	}
	uniq := dedupe(proposalIDs)

	sources := make([]CommitSource, 0, len(uniq))
	segments := make([]Segment, 0)
	claimIndex := map[string]TestClaim{}
	props := make([]*Proposal, 0, len(uniq))

	for _, pid := range uniq {
		p, ok := s.st.Proposals[pid]
		if !ok {
			return nil, fmt.Errorf("%w: proposal %s", ErrNotFound, pid)
		}
		if p.Status != ProposalSubmitted {
			return nil, fmt.Errorf("%w: proposal %s is %s, want submitted",
				ErrConflict, pid, p.Status)
		}
		if p.Review != ReviewApproved {
			return nil, fmt.Errorf("%w: proposal %s not approved", ErrConflict, pid)
		}

		src := CommitSource{
			ProposalID:      p.ID,
			ProposalVersion: p.Version,
			CandidateIDs:    append([]string(nil), p.CandidateIDs...),
		}
		for _, cid := range p.CandidateIDs {
			if cand, ok := s.st.Candidates[cid]; ok {
				src.ChangeUnitIDs = append(src.ChangeUnitIDs, cand.ChangeUnit...)
			}
		}
		src.ChangeUnitIDs = dedupe(src.ChangeUnitIDs)
		sources = append(sources, src)

		segments = append(segments, p.currentSegments()...)
		s.collectClaims(p, claimIndex)
		props = append(props, p)
	}

	claims := sortedClaims(claimIndex)
	merged := &MergedCommit{
		ID:         s.nextID("merge"),
		Subject:    buildSubject(segments),
		Body:       buildBody(segments, claims),
		Sources:    sources,
		Segments:   segments,
		TestClaims: claims,
		MergedAt:   s.now(),
	}

	for _, p := range props {
		p.Status = ProposalMerged
		p.MergedCommit = merged.ID
		p.UpdatedAt = s.now()
	}
	s.st.Merged[merged.ID] = merged
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	cp := *merged
	return &cp, nil
}

func (s *Service) collectClaims(p *Proposal, idx map[string]TestClaim) {
	for _, cid := range p.CandidateIDs {
		cand, ok := s.st.Candidates[cid]
		if !ok {
			continue
		}
		for _, claim := range cand.TestClaims {
			existing, seen := idx[claim.TestName]
			if !seen || rankStatus(claim.Status) > rankStatus(existing.Status) {
				idx[claim.TestName] = claim
			}
		}
	}
}

// rankStatus orders statuses by how much they understate confidence, so a
// merge that sees conflicting evidence never promotes an unknown to pass.
func rankStatus(st TestStatus) int {
	switch st {
	case TestFailed:
		return 4
	case TestUnknown:
		return 3
	case TestSkipped:
		return 2
	case TestPassed:
		return 1
	}
	return 5
}

func sortedClaims(idx map[string]TestClaim) []TestClaim {
	names := make([]string, 0, len(idx))
	for n := range idx {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]TestClaim, 0, len(names))
	for _, n := range names {
		out = append(out, idx[n])
	}
	return out
}

func buildSubject(segments []Segment) string {
	if len(segments) == 0 {
		return "merged commit"
	}
	return segments[0].Title
}

func buildBody(segments []Segment, claims []TestClaim) string {
	var b strings.Builder
	for _, seg := range segments {
		fmt.Fprintf(&b, "## %s\n%s\n\n", seg.Title, seg.Body)
	}
	b.WriteString("## Tests\n")
	if len(claims) == 0 {
		b.WriteString("- no test evidence recorded\n")
	}
	for _, c := range claims {
		extra := ""
		if c.Evidence != "" {
			extra = " (" + c.Evidence + ")"
		}
		fmt.Fprintf(&b, "- %s: %s%s\n", c.TestName, c.Status, extra)
	}
	return strings.TrimRight(b.String(), "\n")
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// VerificationReport cross-checks a merged commit against current state:
// source proposals, preserved human segment values, and live test
// evidence. A mismatch means the stored commit no longer reflects state.
type VerificationReport struct {
	CommitID          string   `json:"commitId"`
	InSync            bool     `json:"inSync"`
	CheckedSources    int      `json:"checkedSources"`
	Problems          []string `json:"problems"`
	SourceProposalIDs []string `json:"sourceProposalIds"`
}

// VerifyMerged recomputes the expected content from current proposals and
// change units and reports any drift. This is the "check current state"
// entry point used after a merge or later edits.
func (s *Service) VerifyMerged(commitID string) (*VerificationReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	merged, ok := s.st.Merged[commitID]
	if !ok {
		return nil, fmt.Errorf("%w: merged commit %s", ErrNotFound, commitID)
	}
	report := &VerificationReport{CommitID: commitID, InSync: true}

	for _, src := range merged.Sources {
		report.CheckedSources++
		report.SourceProposalIDs = append(report.SourceProposalIDs, src.ProposalID)
		p, ok := s.st.Proposals[src.ProposalID]
		if !ok {
			report.InSync = false
			report.Problems = append(report.Problems,
				fmt.Sprintf("source proposal %s no longer exists", src.ProposalID))
			continue
		}
		if p.MergedCommit != commitID {
			report.InSync = false
			report.Problems = append(report.Problems,
				fmt.Sprintf("proposal %s points to %s, not %s",
					p.ID, p.MergedCommit, commitID))
		}
		if p.Version != src.ProposalVersion {
			report.InSync = false
			report.Problems = append(report.Problems,
				fmt.Sprintf("proposal %s advanced from v%d to v%d after merge",
					p.ID, src.ProposalVersion, p.Version))
		}
	}

	// Re-derive test claims from live change-unit evidence.
	live := map[string]TestClaim{}
	for _, src := range merged.Sources {
		for _, uid := range src.ChangeUnitIDs {
			if u, ok := s.st.ChangeUnits[uid]; ok && u.TestName != "" {
				claim := TestClaim{TestName: u.TestName, Status: u.TestStatus}
				if existing, seen := live[u.TestName]; !seen ||
					rankStatus(claim.Status) > rankStatus(existing.Status) {
					live[u.TestName] = claim
				}
			}
		}
	}
	for _, stored := range merged.TestClaims {
		got, ok := live[stored.TestName]
		if !ok {
			report.InSync = false
			report.Problems = append(report.Problems,
				fmt.Sprintf("test %s has no current evidence", stored.TestName))
			continue
		}
		if got.Status != stored.Status {
			report.InSync = false
			report.Problems = append(report.Problems,
				fmt.Sprintf("test %s drifted from %s to %s",
					stored.TestName, stored.Status, got.Status))
		}
	}
	return report, nil
}

// GetMerged returns a copy of a merged commit.
func (s *Service) GetMerged(id string) (*MergedCommit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, ok := s.st.Merged[id]
	if !ok {
		return nil, fmt.Errorf("%w: merged commit %s", ErrNotFound, id)
	}
	cp := *m
	return &cp, nil
}

// ListCandidates returns generated candidates sorted by ID.
func (s *Service) ListCandidates() []Candidate {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, 0, len(s.st.Candidates))
	for id := range s.st.Candidates {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]Candidate, 0, len(ids))
	for _, id := range ids {
		out = append(out, *s.st.Candidates[id])
	}
	return out
}
