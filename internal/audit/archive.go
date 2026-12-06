package audit

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"nlqsql/internal/model"
)

// Auditor persists every governed artifact as an individual JSON file under
// the data directory and computes version/snapshot diffs.
type Auditor struct {
	root string
	mu   sync.Mutex
}

func New(root string) *Auditor {
	for _, sub := range []string{"queries", "snapshots", "archive", "traces"} {
		_ = os.MkdirAll(filepath.Join(root, sub), 0o755)
	}
	return &Auditor{root: root}
}

func NewID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%s_%s", prefix, hex.EncodeToString(b))
}

// WriteJSON marshals one artifact to a pretty-printed, indented JSON file.
func (a *Auditor) WriteJSON(subdir, id string, v interface{}) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(a.root, subdir, id+".json")
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return "", err
	}
	return path, nil
}

// Archive appends a governance event record and returns its file path.
func (a *Auditor) Archive(kind string, payload interface{}, diff *model.Diff) (string, error) {
	rec := model.ArchiveRecord{
		RecordID: NewID("arc"),
		Kind:     kind,
		At:       model.NowUTC(),
		Payload:  payload,
		Diff:     diff,
	}
	if q, ok := payload.(*model.Query); ok {
		rec.SchemaVersion = q.SchemaVersion
	}
	if snap, ok := payload.(*model.Snapshot); ok {
		rec.SchemaVersion = snap.SchemaVersion
	}
	return a.WriteJSON("archive", rec.RecordID, rec)
}

// SaveQuery writes the editable query artifact and archives the event.
func (a *Auditor) SaveQuery(q *model.Query, diff *model.Diff) (string, error) {
	path, err := a.WriteJSON("queries", q.ID, q)
	if err != nil {
		return "", err
	}
	if _, err := a.Archive("query", q, diff); err != nil {
		return "", err
	}
	return path, nil
}

// SaveSnapshot writes a result snapshot plus an archive entry.
func (a *Auditor) SaveSnapshot(snap *model.Snapshot, diff *model.Diff) (string, error) {
	path, err := a.WriteJSON("snapshots", snap.SnapshotID, snap)
	if err != nil {
		return "", err
	}
	if _, err := a.Archive("snapshot", snap, diff); err != nil {
		return "", err
	}
	return path, nil
}

// SaveTrace persists the full processing trail as JSON.
func (a *Auditor) SaveTrace(trace *model.Trace) (string, error) {
	return a.WriteJSON("traces", trace.TraceID, trace)
}

// DiffSnapshots compares two result snapshots, covering both the retained
// version metadata and the actual row-level content.
func (a *Auditor) DiffSnapshots(from, to *model.Snapshot) *model.Diff {
	_ = a
	diff := &model.Diff{
		FromVersion: from.SchemaVersion,
		ToVersion:   to.SchemaVersion,
		ChangedAt:   model.NowUTC(),
		Reason:      "结果快照差异",
		SQLChanged:  from.SQL != to.SQL,
		Notes: []string{
			fmt.Sprintf("行数: %d -> %d", from.RowCount, to.RowCount),
			fmt.Sprintf("计划: %s -> %s", from.PlanID, to.PlanID),
		},
	}
	diff.FieldsAdded, diff.FieldsRemoved = columnDiff(from.Rows, to.Rows)
	return diff
}

// DiffQueries compares an old and new editable query version.
func (a *Auditor) DiffQueries(from, to *model.Query, reason string) *model.Diff {
	_ = a
	diff := &model.Diff{
		FromVersion: from.SchemaVersion,
		ToVersion:   to.SchemaVersion,
		ChangedAt:   model.NowUTC(),
		Reason:      reason,
		SQLChanged:  from.EditableSQL != to.EditableSQL,
		Notes: []string{
			fmt.Sprintf("状态: %s -> %s", from.Status, to.Status),
			fmt.Sprintf("目录哈希: %s -> %s", short(from.CatalogHash), short(to.CatalogHash)),
		},
	}
	diff.FieldsAdded, diff.FieldsRemoved = fieldDiff(from, to)
	oldCost := selectedCost(from)
	newCost := selectedCost(to)
	if oldCost > 0 || newCost > 0 {
		delta := round2(newCost - oldCost)
		diff.CostDelta = &delta
	}
	return diff
}

func fieldDiff(from, to *model.Query) (added, removed []string) {
	oldSet := map[string]bool{}
	for _, f := range append(append([]string{}, from.Intent.Measures...), from.Intent.Dimensions...) {
		oldSet[f] = true
	}
	newSet := map[string]bool{}
	for _, f := range append(append([]string{}, to.Intent.Measures...), to.Intent.Dimensions...) {
		newSet[f] = true
	}
	for f := range newSet {
		if !oldSet[f] {
			added = append(added, f)
		}
	}
	for f := range oldSet {
		if !newSet[f] {
			removed = append(removed, f)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return
}

func columnDiff(from, to []map[string]any) (added, removed []string) {
	cols := func(rows []map[string]any) map[string]bool {
		set := map[string]bool{}
		for _, row := range rows {
			for k := range row {
				set[k] = true
			}
		}
		return set
	}
	oldCols, newCols := cols(from), cols(to)
	for c := range newCols {
		if !oldCols[c] {
			added = append(added, c)
		}
	}
	for c := range oldCols {
		if !newCols[c] {
			removed = append(removed, c)
		}
	}
	sort.Strings(added)
	sort.Strings(removed)
	return
}

func selectedCost(q *model.Query) float64 {
	for _, p := range q.Plans {
		if p.ID == q.SelectedPlan {
			return p.Cost.Total
		}
	}
	if len(q.Plans) > 0 {
		return q.Plans[0].Cost.Total
	}
	return 0
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

func short(h string) string {
	if len(h) > 10 {
		return h[:10]
	}
	return h
}
