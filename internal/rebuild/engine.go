package rebuild

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// Index is the rebuilt lookup structure. It is only swapped in
// atomically after every batch verifies; on failure the old index
// file stays active.
type Index struct {
	Version    int                   `json:"version"`
	BuiltAt    time.Time             `json:"built_at"`
	ManifestID string                `json:"manifest_id"`
	Sessions   map[string]IndexEntry `json:"sessions"`
}

type IndexEntry struct {
	MessageCount   int      `json:"message_count"`
	BranchIDs      []string `json:"branch_ids"`
	AttachmentIDs  []string `json:"attachment_ids"`
	SummaryVersion int      `json:"summary_version"`
}

// BatchRecord is the per-batch JSON journal: it captures the
// rollback point taken before the batch ran and the verification
// result after it finished.
type BatchRecord struct {
	Batch         int           `json:"batch"`
	SessionIDs    []string      `json:"session_ids"`
	RollbackPoint RollbackPoint `json:"rollback_point"`
	Verified      bool          `json:"verified"`
	Findings      []Finding     `json:"findings,omitempty"`
	Error         string        `json:"error,omitempty"`
	RecordedAt    time.Time     `json:"recorded_at"`
}

// RollbackPoint is a snapshot of the index state before a batch.
type RollbackPoint struct {
	IndexVersion int       `json:"index_version"`
	SnapshotFile string    `json:"snapshot_file"`
	TakenAt      time.Time `json:"taken_at"`
}

// RebuildResult summarizes a rebuild run.
type RebuildResult struct {
	OK         bool     `json:"ok"`
	Batches    int      `json:"batches"`
	IndexFile  string   `json:"index_file"`
	RolledBack bool     `json:"rolled_back"`
	Failure    string   `json:"failure,omitempty"`
	BatchFiles []string `json:"batch_files"`
}

const indexFileName = "index.json"

// Rebuild builds a new index in batches of batchSize sessions.
// Before each batch it records a rollback point; after each batch
// it verifies the batch and journals both to batches/batch-N.json.
// If any batch fails, the old index is left untouched and the
// partial new index is discarded.
func Rebuild(s *Store, m *Manifest, batchSize int) (*RebuildResult, error) {
	if batchSize <= 0 {
		batchSize = 10
	}
	ids, err := s.SessionIDs()
	if err != nil {
		return nil, err
	}
	res := &RebuildResult{IndexFile: s.path("index", indexFileName)}

	oldVersion := 0
	var old Index
	if err := readJSON(res.IndexFile, &old); err == nil {
		oldVersion = old.Version
	}
	next := Index{
		Version:    oldVersion + 1,
		BuiltAt:    time.Now().UTC(),
		ManifestID: m.ID,
		Sessions:   map[string]IndexEntry{},
	}

	for start, batchNo := 0, 1; start < len(ids); start, batchNo = start+batchSize, batchNo+1 {
		end := start + batchSize
		if end > len(ids) {
			end = len(ids)
		}
		chunk := ids[start:end]

		rp, err := takeRollbackPoint(s, next, batchNo)
		if err != nil {
			res.Failure = err.Error()
			return res, nil // old index remains active
		}
		rec := BatchRecord{Batch: batchNo, SessionIDs: chunk, RollbackPoint: rp, RecordedAt: time.Now().UTC()}

		var batchErr error
		for _, id := range chunk {
			d, err := s.LoadSession(id)
			if err != nil {
				batchErr = fmt.Errorf("session %s: %w", id, err)
				break
			}
			next.Sessions[id] = indexEntry(d)
		}
		if batchErr == nil {
			rec.Findings = verifyBatch(s, chunk, &next)
			rec.Verified = len(rec.Findings) == 0
			if !rec.Verified {
				batchErr = fmt.Errorf("batch %d verification failed with %d findings", batchNo, len(rec.Findings))
			}
		}
		if batchErr != nil {
			rec.Error = batchErr.Error()
		}
		bf, werr := writeBatchRecord(s, rec)
		if werr == nil {
			res.BatchFiles = append(res.BatchFiles, bf)
		}
		res.Batches++
		if batchErr != nil {
			res.RolledBack = true
			res.Failure = batchErr.Error()
			return res, nil // keep serving the old index
		}
	}

	if err := writeJSON(res.IndexFile, &next); err != nil {
		res.RolledBack = true
		res.Failure = err.Error()
		return res, nil
	}
	res.OK = true
	return res, nil
}

func indexEntry(d *SessionData) IndexEntry {
	e := IndexEntry{SummaryVersion: d.Summary.Version}
	for _, m := range d.Messages {
		if !m.Deleted {
			e.MessageCount++
		}
	}
	for _, b := range d.Branches {
		e.BranchIDs = append(e.BranchIDs, b.ID)
	}
	for _, a := range d.Attachments {
		e.AttachmentIDs = append(e.AttachmentIDs, a.ID)
	}
	sort.Strings(e.BranchIDs)
	sort.Strings(e.AttachmentIDs)
	return e
}

func takeRollbackPoint(s *Store, cur Index, batchNo int) (RollbackPoint, error) {
	rp := RollbackPoint{
		IndexVersion: cur.Version,
		SnapshotFile: s.path("batches", fmt.Sprintf("rollback-%d.json", batchNo)),
		TakenAt:      time.Now().UTC(),
	}
	if err := writeJSON(rp.SnapshotFile, &cur); err != nil {
		return rp, fmt.Errorf("rollback point batch %d: %w", batchNo, err)
	}
	return rp, nil
}

func verifyBatch(s *Store, ids []string, idx *Index) []Finding {
	var out []Finding
	src := Source{Kind: "store", Name: s.dir}
	for _, id := range ids {
		d, err := s.LoadSession(id)
		if err != nil {
			out = append(out, Finding{Kind: "verify_error", SessionID: id, Ref: id, Detail: err.Error(), Source: src})
			continue
		}
		e, ok := idx.Sessions[id]
		if !ok {
			out = append(out, Finding{Kind: "verify_error", SessionID: id, Ref: id, Detail: "missing from new index", Source: src})
			continue
		}
		live := 0
		for _, m := range d.Messages {
			if !m.Deleted {
				live++
			}
		}
		if e.MessageCount != live {
			out = append(out, Finding{Kind: "verify_error", SessionID: id, Ref: id,
				Detail: fmt.Sprintf("indexed %d messages, store has %d", e.MessageCount, live), Source: src})
		}
		if e.SummaryVersion != d.Summary.Version {
			out = append(out, Finding{Kind: "summary_version_mismatch", SessionID: id, Ref: id,
				Detail: fmt.Sprintf("indexed summary v%d, store has v%d", e.SummaryVersion, d.Summary.Version), Source: src})
		}
	}
	return out
}

func writeBatchRecord(s *Store, rec BatchRecord) (string, error) {
	p := s.path("batches", fmt.Sprintf("batch-%d.json", rec.Batch))
	return p, writeJSON(p, &rec)
}

// LoadIndex reads the currently active (old, if rebuild failed) index.
func LoadIndex(s *Store) (*Index, error) {
	var idx Index
	if err := readJSON(s.path("index", indexFileName), &idx); err != nil {
		if os.IsNotExist(err) {
			return &Index{Sessions: map[string]IndexEntry{}}, nil
		}
		return nil, err
	}
	return &idx, nil
}

// BatchRecords returns all journaled batch record files.
func (s *Store) BatchRecords() ([]string, error) {
	entries, err := os.ReadDir(s.path("batches"))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		out = append(out, filepath.Join(s.path("batches"), e.Name()))
	}
	sort.Strings(out)
	return out, nil
}
