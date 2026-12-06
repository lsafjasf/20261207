// Package factchain restores the fact chain of a release note from commits,
// incidents and rollback records. Every source is associated with a release
// version; recovery only reads records of the target version, which keeps
// old incidents out of new announcements.
package factchain

import (
	"sort"
	"strings"
	"time"

	"changenotes/internal/domain"
	"changenotes/internal/store"
)

const rfc3339 = time.RFC3339

// RecoveryResult summarizes a recovery run.
type RecoveryResult struct {
	ReleaseVersion       string              `json:"release_version"`
	Created              int                 `json:"created"`
	Refreshed            int                 `json:"refreshed"`
	Paragraphs           []*domain.Paragraph `json:"paragraphs"`
	SourceCounts         map[string]int      `json:"source_counts"`
	ExcludedOtherVersion []string            `json:"excluded_other_version_records"`
}

// ParagraphID is the stable paragraph identifier for a fact key.
func ParagraphID(factKey string) string {
	return "P-" + strings.ReplaceAll(factKey, ":", "-")
}

func sectionRank(section string) int {
	switch section {
	case "features":
		return 1
	case "fixes":
		return 2
	case "changes":
		return 3
	case "incidents":
		return 4
	case "rollbacks":
		return 5
	case "notes":
		return 6
	default:
		return 7
	}
}

func commitSection(t string) string {
	switch t {
	case "feat", "feature":
		return "features"
	case "fix", "bugfix":
		return "fixes"
	default:
		return "changes"
	}
}

func nowStamp(now time.Time) string { return now.UTC().Format(rfc3339) }

// Recover upserts paragraphs for exactly the records tagged with version.
// Existing paragraphs keep their id, order, review state and history; only
// source-derived content is refreshed.
func Recover(st *store.Store, version, actor string, now time.Time) (*RecoveryResult, error) {
	st.Lock()
	defer st.Unlock()
	state := st.State()
	if !releaseExists(state, version) {
		return nil, domain.NotFound("发布版本不存在: " + version)
	}
	stamp := nowStamp(now)

	commits := make([]*domain.Commit, 0)
	incidents := make([]*domain.Incident, 0)
	rollbacks := make([]*domain.Rollback, 0)
	excluded := make([]string, 0)
	for _, c := range state.Commits {
		if c.ReleaseVersion == version {
			commits = append(commits, c)
		} else {
			excluded = append(excluded, "commit:"+c.ID+"@"+c.ReleaseVersion)
		}
	}
	for _, in := range state.Incidents {
		if in.ReleaseVersion == version {
			incidents = append(incidents, in)
		} else {
			excluded = append(excluded, "incident:"+in.ID+"@"+in.ReleaseVersion)
		}
	}
	for _, rb := range state.Rollbacks {
		if rb.ReleaseVersion == version {
			rollbacks = append(rollbacks, rb)
		} else {
			excluded = append(excluded, "rollback:"+rb.ID+"@"+rb.ReleaseVersion)
		}
	}
	sort.Slice(commits, func(i, j int) bool { return commits[i].CommittedAt < commits[j].CommittedAt })
	sort.Slice(incidents, func(i, j int) bool { return incidents[i].OpenedAt < incidents[j].OpenedAt })
	sort.Slice(rollbacks, func(i, j int) bool { return rollbacks[i].CreatedAt < rollbacks[j].CreatedAt })

	existing := map[string]*domain.Paragraph{}
	maxOrder := 0
	for _, p := range state.Paragraphs {
		if p.ReleaseVersion == version {
			existing[p.FactKey] = p
			if p.Order > maxOrder {
				maxOrder = p.Order
			}
		}
	}

	type draft struct {
		factKey, dedupKey, section, title, text, sourceStatus string
		refs                                                  []domain.SourceRef
		sortAt                                                string
	}
	drafts := make([]draft, 0, len(commits)+len(incidents)+len(rollbacks))
	for _, c := range commits {
		refs := []domain.SourceRef{{Kind: domain.SourceCommit, ID: c.ID}}
		if c.LinkedIncidentID != "" {
			refs = append(refs, domain.SourceRef{Kind: domain.SourceIncident, ID: c.LinkedIncidentID})
		}
		if c.LinkedRollbackID != "" {
			refs = append(refs, domain.SourceRef{Kind: domain.SourceRollback, ID: c.LinkedRollbackID})
		}
		key := c.DedupKey
		if key == "" {
			key = "commit:" + c.ID
		}
		drafts = append(drafts, draft{
			factKey: "commit:" + c.ID, dedupKey: key, section: commitSection(c.Type),
			title: "提交 " + c.ID + " · " + c.Author, text: c.Message,
			refs: refs, sortAt: c.CommittedAt,
		})
	}
	for _, in := range incidents {
		refs := []domain.SourceRef{{Kind: domain.SourceIncident, ID: in.ID}}
		for _, cid := range in.RelatedCommitIDs {
			refs = append(refs, domain.SourceRef{Kind: domain.SourceCommit, ID: cid})
		}
		if in.RollbackID != "" {
			refs = append(refs, domain.SourceRef{Kind: domain.SourceRollback, ID: in.RollbackID})
		}
		drafts = append(drafts, draft{
			factKey: "incident:" + in.ID, dedupKey: "incident:" + in.ID, section: "incidents",
			title: "故障 " + in.ID + " · " + in.Severity, text: in.Title + "：" + in.Summary,
			sourceStatus: in.Status, refs: refs, sortAt: in.OpenedAt,
		})
	}
	for _, rb := range rollbacks {
		refs := []domain.SourceRef{
			{Kind: domain.SourceRollback, ID: rb.ID},
			{Kind: domain.SourceIncident, ID: rb.IncidentID},
			{Kind: domain.SourceCommit, ID: rb.RolledBackCommitID},
		}
		drafts = append(drafts, draft{
			factKey: "rollback:" + rb.ID, dedupKey: "rollback:" + rb.ID, section: "rollbacks",
			title: "回滚 " + rb.ID + " · " + rb.Status, text: rb.Reason,
			sourceStatus: rb.Status, refs: refs, sortAt: rb.CreatedAt,
		})
	}
	sort.SliceStable(drafts, func(i, j int) bool {
		if sectionRank(drafts[i].section) != sectionRank(drafts[j].section) {
			return sectionRank(drafts[i].section) < sectionRank(drafts[j].section)
		}
		return drafts[i].sortAt < drafts[j].sortAt
	})

	result := &RecoveryResult{
		ReleaseVersion:       version,
		Paragraphs:           []*domain.Paragraph{},
		SourceCounts:         map[string]int{"commits": len(commits), "incidents": len(incidents), "rollbacks": len(rollbacks)},
		ExcludedOtherVersion: excluded,
	}
	defaultOrder := 0
	for _, d := range drafts {
		defaultOrder++
		if p, ok := existing[d.factKey]; ok {
			p.DedupKey = d.dedupKey
			p.Section = d.section
			p.Title = d.title
			p.Text = d.text
			p.SourceRefs = d.refs
			p.SourceStatus = d.sourceStatus
			p.UpdatedAt = stamp
			result.Refreshed++
			result.Paragraphs = append(result.Paragraphs, p)
			continue
		}
		if defaultOrder > maxOrder {
			maxOrder = defaultOrder
		}
		p := &domain.Paragraph{
			ID: ParagraphID(d.factKey), ReleaseVersion: version, Section: d.section,
			FactKey: d.factKey, DedupKey: d.dedupKey, Title: d.title, Text: d.text,
			Origin: domain.OriginRecovered, State: domain.StateDraft, Order: defaultOrder,
			SourceRefs: d.refs, SourceStatus: d.sourceStatus,
			CreatedAt: stamp, UpdatedAt: stamp,
			History: []domain.ParagraphEvent{{
				At: stamp, Action: "recovered", To: domain.StateDraft, Actor: actor,
				Reason: "从提交/故障/回滚记录恢复事实链",
			}},
		}
		state.Paragraphs = append(state.Paragraphs, p)
		result.Created++
		result.Paragraphs = append(result.Paragraphs, p)
	}

	for _, rel := range state.Releases {
		if rel.Version == version && rel.Stage == domain.StageDraft {
			rel.Stage = domain.StageRecovered
		}
		if rel.Version == version {
			rel.UpdatedAt = stamp
		}
	}
	ev := &domain.AuditEvent{
		ID: st.NextIDLocked("EV"), At: stamp, Actor: actor,
		Action: "fact_chain_recovered", ReleaseVersion: version,
		Detail: "created=" + itoa(result.Created) + " refreshed=" + itoa(result.Refreshed) +
			" sources=" + itoa(len(commits)+len(incidents)+len(rollbacks)) +
			" excluded_other_version=" + itoa(len(excluded)),
	}
	state.Events = append(state.Events, ev)

	if err := st.PersistLocked(store.TableParagraphs); err != nil {
		return nil, err
	}
	if err := st.PersistLocked(store.TableReleases); err != nil {
		return nil, err
	}
	if err := st.PersistLocked(store.TableEvents); err != nil {
		return nil, err
	}
	sortParagraphs(result.Paragraphs)
	return result, nil
}

func sortParagraphs(ps []*domain.Paragraph) {
	sort.Slice(ps, func(i, j int) bool {
		if ps[i].Order != ps[j].Order {
			return ps[i].Order < ps[j].Order
		}
		return ps[i].ID < ps[j].ID
	})
}

func releaseExists(state *store.State, version string) bool {
	for _, r := range state.Releases {
		if r.Version == version {
			return true
		}
	}
	return false
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
