package memory

import "fmt"

// ArtifactCheck is one cross-check against the JSON ledgers on disk.
type ArtifactCheck struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// VerifySnapshotLedger reloads the ledgers from dir and checks every
// historical snapshot: its stored digest must match its refs, and the final
// snapshot must agree with the current memories.json projection. This is the
// "核对历史快照" step of the local mock replay.
func VerifySnapshotLedger(dir string) ([]ArtifactCheck, error) {
	svc, err := New(Config{DataDir: dir})
	if err != nil {
		return nil, err
	}
	history := svc.ListHistory(0)
	memories := svc.ListMemories(Filter{})

	checks := []ArtifactCheck{}
	snapshotCount := 0
	var lastSnapshot *Snapshot
	for _, entry := range history {
		if entry.Type != "snapshot" || entry.Snapshot == nil {
			continue
		}
		snapshotCount++
		snap := entry.Snapshot
		want := DigestRefs(snap.Refs)
		ok := want == snap.Digest
		checks = append(checks, ArtifactCheck{
			ID:     fmt.Sprintf("snapshot-digest-%s", snap.Label),
			Name:   "历史快照摘要自洽: " + snap.Label,
			OK:     ok,
			Detail: fmt.Sprintf("stored=%s recomputed=%s refs=%d", snap.Digest, want, len(snap.Refs)),
		})
		lastSnapshot = snap
	}
	checks = append(checks, ArtifactCheck{
		ID:     "snapshot-present",
		Name:   "历史快照数量",
		OK:     snapshotCount >= 1,
		Detail: fmt.Sprintf("found %d snapshots", snapshotCount),
	})

	if lastSnapshot != nil {
		currentRefs := make([]MemoryRef, 0, len(memories))
		for _, m := range memories {
			currentRefs = append(currentRefs, MemoryRef{
				ID: m.ID, Kind: m.Kind, Status: m.Status, Version: m.Version, Fingerprint: m.Fingerprint,
			})
		}
		currentDigest := DigestRefs(currentRefs)
		ok := currentDigest == lastSnapshot.Digest && len(currentRefs) == len(lastSnapshot.Refs)
		checks = append(checks, ArtifactCheck{
			ID:     "snapshot-final-matches-memories",
			Name:   "最终历史快照与 memories.json 一致",
			OK:     ok,
			Detail: fmt.Sprintf("snapshot=%s(%d refs) memories=%s(%d records)", lastSnapshot.Digest, len(lastSnapshot.Refs), currentDigest, len(currentRefs)),
		})
	}
	return checks, nil
}

// VerifyFailureLedger checks that the failure records on disk carry the
// expected codes/sessions. expected maps a stable check id to the wanted
// number of records with the given code.
func VerifyFailureLedger(dir string, expected map[string]int) ([]ArtifactCheck, []FailureRecord, error) {
	svc, err := New(Config{DataDir: dir})
	if err != nil {
		return nil, nil, err
	}
	failures := svc.ListFailures()
	counts := map[string]int{}
	for _, f := range failures {
		counts[f.Code]++
	}
	checks := make([]ArtifactCheck, 0, len(expected)+1)
	for code, want := range expected {
		got := counts[code]
		checks = append(checks, ArtifactCheck{
			ID:     "failure-count-" + code,
			Name:   "失败记录数量: " + code,
			OK:     got == want,
			Detail: fmt.Sprintf("expected=%d actual=%d", want, got),
		})
	}
	return checks, failures, nil
}
