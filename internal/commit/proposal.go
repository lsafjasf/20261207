package commit

import (
	"fmt"
	"sort"
)

// CreateProposalInput assembles a new segment-editable proposal from
// generated candidates.
type CreateProposalInput struct {
	CandidateIDs []string `json:"candidateIds"`
	Author       string   `json:"author"`
}

// CreateProposal builds a draft proposal from candidates. Each candidate
// contributes one independently editable segment; segment version 1 is
// the generated (non-manual) baseline.
func (s *Service) CreateProposal(in CreateProposalInput) (*Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(in.CandidateIDs) == 0 {
		return nil, fmt.Errorf("%w: proposal needs at least one candidate", ErrValidation)
	}
	now := s.now()
	segments := map[string]*SegmentState{}
	order := make([]string, 0, len(in.CandidateIDs))
	seen := map[string]bool{}
	for _, cid := range in.CandidateIDs {
		cand, ok := s.st.Candidates[cid]
		if !ok {
			return nil, fmt.Errorf("%w: candidate %s", ErrNotFound, cid)
		}
		if seen[cid] {
			continue
		}
		seen[cid] = true
		key := fmt.Sprintf("seg-%d", len(order)+1)
		base := SegmentVersion{
			Version: 1, Title: cand.Summary, Body: cand.Body,
			EditedBy: in.Author, Manual: false, CreatedAt: now,
		}
		segments[key] = &SegmentState{Key: key, Current: base, Versions: []SegmentVersion{base}}
		order = append(order, key)
	}

	p := &Proposal{
		ID:           s.nextID("prop"),
		Status:       ProposalDraft,
		Segments:     segments,
		SegmentOrder: order,
		CandidateIDs: append([]string(nil), in.CandidateIDs...),
		Review:       ReviewPending,
		Version:      1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	s.st.Proposals[p.ID] = p
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneProposal(p), nil
}

// EditSegmentInput updates one segment. Human edits are appended as a new
// immutable segment version; the previous value stays in Versions.
type EditSegmentInput struct {
	Title  string `json:"title"`
	Body   string `json:"body"`
	Editor string `json:"editor"`
}

// EditSegment applies a human edit to a single segment. It supports
// piecewise (per-segment) confirmation: every other segment is untouched.
func (s *Service) EditSegment(proposalID, segmentKey string, in EditSegmentInput) (*Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	p, err := s.mustEditableProposal(proposalID)
	if err != nil {
		return nil, err
	}
	seg, ok := p.Segments[segmentKey]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSegmentMissing, segmentKey)
	}
	if in.Title == "" && in.Body == "" {
		return nil, fmt.Errorf("%w: segment edit must change title or body", ErrValidation)
	}
	title, body := seg.Current.Title, seg.Current.Body
	if in.Title != "" {
		title = in.Title
	}
	if in.Body != "" {
		body = in.Body
	}
	next := SegmentVersion{
		Version:   seg.Current.Version + 1,
		Title:     title,
		Body:      body,
		EditedBy:  in.Editor,
		Manual:    true,
		CreatedAt: s.now(),
	}
	seg.Versions = append(seg.Versions, next)
	seg.Current = next
	p.Version++
	p.UpdatedAt = s.now()
	if err := s.persistLocked(); err != nil {
		return nil, err
	}
	return cloneProposal(p), nil
}

// SegmentHistory returns every preserved version of one segment,
// including the generated baseline and all manual edits.
func (s *Service) SegmentHistory(proposalID, segmentKey string) ([]SegmentVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.st.Proposals[proposalID]
	if !ok {
		return nil, fmt.Errorf("%w: proposal %s", ErrNotFound, proposalID)
	}
	seg, ok := p.Segments[segmentKey]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrSegmentMissing, segmentKey)
	}
	return append([]SegmentVersion(nil), seg.Versions...), nil
}

func (s *Service) mustEditableProposal(id string) (*Proposal, error) {
	p, ok := s.st.Proposals[id]
	if !ok {
		return nil, fmt.Errorf("%w: proposal %s", ErrNotFound, id)
	}
	if p.Status == ProposalMerged || p.Status == ProposalArchived {
		return nil, fmt.Errorf("%w: proposal %s is %s", ErrConflict, id, p.Status)
	}
	return p, nil
}

// GetProposal returns a detached copy of a proposal.
func (s *Service) GetProposal(id string) (*Proposal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.st.Proposals[id]
	if !ok {
		return nil, fmt.Errorf("%w: proposal %s", ErrNotFound, id)
	}
	return cloneProposal(p), nil
}

// ListProposals returns all proposals sorted by ID.
func (s *Service) ListProposals() []Proposal {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := make([]string, 0, len(s.st.Proposals))
	for id := range s.st.Proposals {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]Proposal, 0, len(ids))
	for _, id := range ids {
		out = append(out, *cloneProposal(s.st.Proposals[id]))
	}
	return out
}

// cloneProposal returns a deep copy so callers cannot mutate stored state.
func cloneProposal(p *Proposal) *Proposal {
	cp := *p
	cp.Segments = map[string]*SegmentState{}
	for k, seg := range p.Segments {
		segCopy := *seg
		segCopy.Versions = append([]SegmentVersion(nil), seg.Versions...)
		cp.Segments[k] = &segCopy
	}
	cp.SegmentOrder = append([]string(nil), p.SegmentOrder...)
	cp.CandidateIDs = append([]string(nil), p.CandidateIDs...)
	cp.ReviewTrail = append([]ReviewRecord(nil), p.ReviewTrail...)
	return &cp
}

// currentSegments renders the proposal's segments in order.
func (p *Proposal) currentSegments() []Segment {
	out := make([]Segment, 0, len(p.SegmentOrder))
	for _, key := range p.SegmentOrder {
		cur := p.Segments[key].Current
		out = append(out, Segment{Key: key, Title: cur.Title, Body: cur.Body})
	}
	return out
}
