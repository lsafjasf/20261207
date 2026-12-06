package service

import (
	"fmt"
	"sort"
	"strings"

	"changenotes/internal/domain"
	"changenotes/internal/store"
)

type mergeGroup struct {
	key          string
	section      string
	title        string
	text         string
	order        int
	origins      []string
	refs         []domain.SourceRef
	paragraph    *domain.Paragraph
	reviewState  string
	sourceStatus string
	hasPara      bool
	blocked      bool
}

func appendUniqueOrigin(list []string, origin string) []string {
	for _, o := range list {
		if o == origin {
			return list
		}
	}
	return append(list, origin)
}

func unionRefs(existing []domain.SourceRef, add []domain.SourceRef) []domain.SourceRef {
	seen := map[string]bool{}
	out := make([]domain.SourceRef, 0, len(existing)+len(add))
	for _, r := range append(append([]domain.SourceRef{}, existing...), add...) {
		k := refKey(r)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, r)
	}
	return out
}

func sanitizeKey(key string) string {
	var b strings.Builder
	for _, r := range key {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

// Deliver merges recovered paragraphs with human summaries and published
// snapshot paragraphs, removes duplicates by dedup key / shared source,
// persists any new paragraph, and writes the final note to a JSON file.
func (s *Service) Deliver(version, actor string) (*domain.Delivery, error) {
	s.store.Lock()
	defer s.store.Unlock()
	state := s.store.State()
	rel := findRelease(state, version)
	if rel == nil {
		return nil, domain.NotFound("发布版本不存在: " + version)
	}
	at := stamp(s.now())
	if actor == "" {
		actor = "operator"
	}

	paragraphs := paragraphsOf(state, version)
	summaries := make([]*domain.ManualSummary, 0)
	for _, m := range state.Summaries {
		if m.ReleaseVersion == version {
			summaries = append(summaries, m)
		}
	}
	snapshotParas := make([]domain.SnapshotParagraph, 0)
	for _, snap := range state.Snapshots {
		if snap.ReleaseVersion != version {
			continue
		}
		snapshotParas = append(snapshotParas, snap.Paragraphs...)
	}

	groups := map[string]*mergeGroup{}
	keyOrder := make([]string, 0)
	getGroup := func(key, section string) *mergeGroup {
		g, ok := groups[key]
		if !ok {
			g = &mergeGroup{key: key, section: section, origins: []string{}, refs: []domain.SourceRef{}}
			groups[key] = g
			keyOrder = append(keyOrder, key)
		}
		if g.section == "" && section != "" {
			g.section = section
		}
		return g
	}
	resolve := func(key, section string, refs []domain.SourceRef) *mergeGroup {
		if key != "" {
			if g, ok := groups[key]; ok {
				return g
			}
		}
		bestKey := ""
		bestOverlap := 0
		for k, g := range groups {
			overlap := 0
			for _, r := range refs {
				if hasRefIn(g.refs, r.Kind, r.ID) {
					overlap++
				}
			}
			if overlap > bestOverlap {
				bestOverlap, bestKey = overlap, k
			}
		}
		if bestKey != "" {
			return groups[bestKey]
		}
		if key == "" {
			key = "fact-" + fmt.Sprintf("%d", len(keyOrder)+1)
		}
		return getGroup(key, section)
	}

	excludedGroups := 0
	withdrawnIDs := []string{}
	maxOrder := 0
	for _, p := range paragraphs {
		if p.State == domain.StateWithdrawn || p.State == domain.StateRejected {
			excludedGroups++
			if p.State == domain.StateWithdrawn {
				withdrawnIDs = append(withdrawnIDs, p.ID)
			}
		}
		key := p.DedupKey
		if key == "" {
			key = p.FactKey
		}
		g := getGroup(key, p.Section)
		g.paragraph = p
		g.hasPara = true
		g.order = p.Order
		g.title = p.Title
		g.text = p.Text
		g.reviewState = p.State
		g.sourceStatus = p.SourceStatus
		g.origins = appendUniqueOrigin(g.origins, p.Origin)
		g.refs = unionRefs(g.refs, p.SourceRefs)
		if p.State == domain.StateWithdrawn || p.State == domain.StateRejected {
			g.blocked = true
		}
		if p.Order > maxOrder {
			maxOrder = p.Order
		}
	}

	for _, m := range summaries {
		g := resolve(m.DedupKey, m.Section, m.SourceRefs)
		g.origins = appendUniqueOrigin(g.origins, domain.OriginManual)
		g.refs = unionRefs(g.refs, m.SourceRefs)
		g.text = m.Text
		if g.section == "" {
			g.section = m.Section
		}
		if g.reviewState == "" {
			g.reviewState = domain.StateDraft
		}
	}

	newFromInputs := 0
	for _, sp := range snapshotParas {
		key := sp.DedupKey
		g := resolve(key, sp.Section, sp.SourceRefs)
		g.origins = appendUniqueOrigin(g.origins, domain.OriginSnapshot)
		g.refs = unionRefs(g.refs, sp.SourceRefs)
		if g.text == "" {
			g.text = sp.Text
		}
		if g.section == "" {
			g.section = sp.Section
		}
		if g.reviewState == "" {
			g.reviewState = domain.StateDraft
		}
		if !g.hasPara {
			newFromInputs++
			maxOrder++
			p := &domain.Paragraph{
				ID:             "P-" + sanitizeKey(g.key),
				ReleaseVersion: version,
				Section:        g.section,
				FactKey:        "merged:" + g.key,
				DedupKey:       g.key,
				Title:          g.title,
				Text:           g.text,
				Origin:         domain.OriginSnapshot,
				State:          domain.StateApproved,
				Order:          maxOrder,
				SourceRefs:     cloneRefs(g.refs),
				CreatedAt:      at,
				UpdatedAt:      at,
				History: []domain.ParagraphEvent{{
					At: at, Action: "merged_from_snapshot", To: domain.StateApproved, Actor: actor,
					Reason: "已发布快照独有段落，去重合并后入库",
				}},
			}
			if containsOrigin(g.origins, domain.OriginManual) {
				p.Origin = domain.OriginManual
				p.ExtraOrigins = []string{domain.OriginSnapshot}
				p.History[0].Action = "merged_from_manual_and_snapshot"
			}
			state.Paragraphs = append(state.Paragraphs, p)
			g.paragraph = p
			g.hasPara = true
			g.order = p.Order
			g.reviewState = p.State
		}
	}

	activeGroups := make([]*mergeGroup, 0, len(keyOrder))
	for _, key := range keyOrder {
		g := groups[key]
		if g.blocked {
			continue
		}
		activeGroups = append(activeGroups, g)
	}
	sort.SliceStable(activeGroups, func(i, j int) bool {
		if activeGroups[i].order != activeGroups[j].order {
			return activeGroups[i].order < activeGroups[j].order
		}
		return activeGroups[i].key < activeGroups[j].key
	})

	items := make([]domain.NoteItem, 0, len(activeGroups))
	keys := make([]string, 0, len(activeGroups))
	groupCount := 0
	for _, g := range activeGroups {
		origins := orderedOrigins(g.origins)
		items = append(items, domain.NoteItem{
			Key: g.key, ParagraphID: paraIDOf(g), Section: g.section, Order: len(items) + 1,
			Title: g.title, Text: g.text, Origins: origins,
			ReviewState: g.reviewState, SourceStatus: g.sourceStatus, Sources: cloneRefs(g.refs),
		})
		keys = append(keys, g.key)
		if len(g.origins) > 1 || g.hasPara && (containsOrigin(g.origins, domain.OriginManual) || containsOrigin(g.origins, domain.OriginSnapshot)) {
			groupCount++
		}
	}

	revision := 1
	for _, d := range state.Deliveries {
		if d.ReleaseVersion == version && d.Revision >= revision {
			revision = d.Revision + 1
		}
	}
	report := domain.DedupReport{
		InputManual:             len(summaries),
		InputSnapshot:           len(snapshotParas),
		RecoveredParagraphs:     len(paragraphs),
		DedupGroups:             groupCount,
		DuplicateEntriesRemoved: len(paragraphs) + len(summaries) + len(snapshotParas) - len(groups),
		NewParagraphsFromInputs: newFromInputs,
		WithdrawnExcluded:       excludedGroups,
		Keys:                    keys,
	}
	if report.DuplicateEntriesRemoved < 0 {
		report.DuplicateEntriesRemoved = 0
	}

	delivery := &domain.Delivery{
		ID:                    s.store.NextIDLocked("DLV"),
		ReleaseVersion:        version,
		Revision:              revision,
		Actor:                 actor,
		CreatedAt:             at,
		Stage:                 domain.StageDelivered,
		ItemCount:             len(items),
		Items:                 items,
		Dedup:                 report,
		WithdrawnParagraphIDs: withdrawnIDs,
		FilePath:              s.store.DeliveryPath(version),
	}
	path, err := s.store.WriteDeliveryJSON(delivery)
	if err != nil {
		return nil, err
	}
	delivery.FilePath = path
	if err := s.store.WriteLatestDeliveryJSON(delivery); err != nil {
		return nil, err
	}
	state.Deliveries = append(state.Deliveries, delivery)
	rel.Stage = domain.StageDelivered
	rel.DeliveryRev = revision
	rel.UpdatedAt = at
	addAuditLocked(state, s.store, "note_delivered", version, delivery.ID,
		fmt.Sprintf("revision=%d items=%d duplicates_removed=%d file=%s", revision, len(items), report.DuplicateEntriesRemoved, path),
		actor, at)

	for _, table := range []string{store.TableParagraphs, store.TableReleases, store.TableDeliveries, store.TableEvents} {
		if err := s.store.PersistLocked(table); err != nil {
			return nil, err
		}
	}
	return clonePtr(delivery), nil
}

func paraIDOf(g *mergeGroup) string {
	if g.paragraph != nil {
		return g.paragraph.ID
	}
	return ""
}

func hasRefIn(refs []domain.SourceRef, kind, id string) bool {
	for _, r := range refs {
		if r.Kind == kind && r.ID == id {
			return true
		}
	}
	return false
}

func containsOrigin(list []string, want string) bool {
	for _, o := range list {
		if o == want {
			return true
		}
	}
	return false
}

func orderedOrigins(list []string) []string {
	rank := map[string]int{domain.OriginRecovered: 0, domain.OriginManual: 1, domain.OriginSnapshot: 2}
	out := append([]string{}, list...)
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i]] < rank[out[j]] })
	return out
}

func cloneRefs(in []domain.SourceRef) []domain.SourceRef {
	out := make([]domain.SourceRef, len(in))
	copy(out, in)
	return out
}

// GetDelivery returns a delivery revision; revision 0 means the latest.
func (s *Service) GetDelivery(version string, revision int) (*domain.Delivery, error) {
	s.store.RLock()
	defer s.store.RUnlock()
	var found *domain.Delivery
	for _, d := range s.store.State().Deliveries {
		if d.ReleaseVersion != version {
			continue
		}
		if revision == 0 || d.Revision == revision {
			if found == nil || d.Revision > found.Revision {
				found = d
			}
		}
	}
	if found == nil {
		return nil, domain.NotFound("尚未投递发布说明: " + version)
	}
	return clonePtr(found), nil
}

// AddSummary records a human-written summary for a release.
func (s *Service) AddSummary(version, author, text, dedupKey, section string, refs []domain.SourceRef) (*domain.ManualSummary, error) {
	if strings.TrimSpace(text) == "" {
		return nil, domain.Invalid("摘要文本不能为空")
	}
	s.store.Lock()
	defer s.store.Unlock()
	state := s.store.State()
	if findRelease(state, version) == nil {
		return nil, domain.NotFound("发布版本不存在: " + version)
	}
	at := stamp(s.now())
	m := &domain.ManualSummary{
		ID: s.store.NextIDLocked("MS"), ReleaseVersion: version, Author: author,
		CreatedAt: at, DedupKey: dedupKey, Section: section, Text: text,
		SourceRefs: cloneRefs(refs),
	}
	if m.Author == "" {
		m.Author = "operator"
	}
	state.Summaries = append(state.Summaries, m)
	addAuditLocked(state, s.store, "manual_summary_added", version, m.ID, "人工摘要已录入", author, at)
	if err := s.store.PersistLocked(store.TableSummaries); err != nil {
		return nil, err
	}
	if err := s.store.PersistLocked(store.TableEvents); err != nil {
		return nil, err
	}
	return clonePtr(m), nil
}
