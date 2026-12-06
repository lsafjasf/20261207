package mock

import (
	"fmt"
	"time"

	"memorymerge/internal/memory"
)

// Check is one asserted invariant of the replay.
type Check struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// Report is the deterministic replay result written to out/replay-report.json
// and printed by cmd/mockreplay.
type Report struct {
	Scenario       string                 `json:"scenario"`
	OK             bool                   `json:"ok"`
	StartedAt      time.Time              `json:"started_at"`
	FinishedAt     time.Time              `json:"finished_at"`
	DataDir        string                 `json:"data_dir"`
	Checks         []Check                `json:"checks"`
	Counts         map[string]int         `json:"counts"`
	FailureRecords []memory.FailureRecord `json:"failure_records"`
	Snapshots      []memory.Snapshot      `json:"snapshots"`
}

type virtualClock struct{ t time.Time }

func (c *virtualClock) Now() time.Time          { return c.t }
func (c *virtualClock) Advance(d time.Duration) { c.t = c.t.Add(d) }

type engine struct {
	svc    *memory.Service
	vc     *virtualClock
	report *Report
	checks []Check
	allOK  bool
}

// RunReplay executes the full deterministic narrative in dataDir. The ledger
// files are reset first so repeated runs produce the same scenario state.
// Assertion failures are returned in the report (OK=false); only setup/io
// errors are returned as Go errors.
func RunReplay(dataDir string) (*Report, error) {
	started := time.Now()
	store, err := memory.NewStore(dataDir)
	if err != nil {
		return nil, err
	}
	if err := store.RemoveLedgers(); err != nil {
		return nil, err
	}
	vc := &virtualClock{t: cst(2026, time.December, 1, 9, 0)}
	svc, err := memory.New(memory.Config{DataDir: dataDir, Clock: vc.Now})
	if err != nil {
		return nil, err
	}
	e := &engine{
		svc:    svc,
		vc:     vc,
		allOK:  true,
		report: &Report{Scenario: scenarioName, DataDir: dataDir, StartedAt: started},
	}

	e.phaseIngest()
	e.phaseOperations()
	e.phaseDeleteAndReplay()
	e.phaseSemanticChecks()
	e.phaseDiskCrossChecks()

	stats := svc.Stats()
	e.report.Counts = map[string]int{
		"sessions":           stats.Sessions,
		"deleted_sessions":   stats.DeletedSessions,
		"memories":           stats.Memories,
		"long_term":          stats.LongTerm,
		"temporary":          stats.Temporary,
		"active":             stats.Active,
		"conflicted":         stats.Conflicted,
		"conflicts_open":     stats.ConflictsOpen,
		"operations":         stats.Operations,
		"operations_applied": stats.OperationsApplied,
		"history_entries":    stats.HistoryEntries,
		"failures":           stats.Failures,
		"snapshots":          stats.Snapshots,
		"checks_total":       len(e.checks),
		"checks_passed":      countPassed(e.checks),
		"checks_failed":      len(e.checks) - countPassed(e.checks),
	}
	e.report.FailureRecords = svc.ListFailures()
	for _, h := range svc.ListHistory(0) {
		if h.Type == "snapshot" && h.Snapshot != nil {
			e.report.Snapshots = append(e.report.Snapshots, *h.Snapshot)
		}
	}
	e.report.Checks = e.checks
	e.report.OK = e.allOK
	e.report.FinishedAt = time.Now()
	return e.report, nil
}

func countPassed(checks []Check) int {
	n := 0
	for _, c := range checks {
		if c.OK {
			n++
		}
	}
	return n
}

func (e *engine) check(id, name string, ok bool, detail string) {
	if !ok {
		e.allOK = false
	}
	e.checks = append(e.checks, Check{ID: id, Name: name, OK: ok, Detail: detail})
}

func (e *engine) checkErr(id, name string, err error, wantCode string) bool {
	if err == nil {
		e.check(id, name, false, "期望错误 "+wantCode+"，但调用成功")
		return false
	}
	de, ok := memory.AsDomainError(err)
	if !ok {
		e.check(id, name, false, "返回非领域错误: "+err.Error())
		return false
	}
	if de.Code != wantCode {
		e.check(id, name, false, fmt.Sprintf("错误码期望 %s，实际 %s（%s）", wantCode, de.Code, de.Message))
		return false
	}
	e.check(id, name, true, de.Code+": "+de.Message)
	return true
}

// idForItem resolves the current memory ID carrying a given source event.
func (e *engine) idForItem(sessionID, itemID string) (string, error) {
	for _, m := range e.svc.ListMemories(memory.Filter{}) {
		for _, ref := range m.Sources {
			if ref.SessionID == sessionID && ref.ItemID == itemID {
				return m.ID, nil
			}
		}
	}
	return "", fmt.Errorf("找不到来源 %s/%s 的记忆", sessionID, itemID)
}

func (e *engine) conflictByTopic(topic string) *memory.Conflict {
	for _, c := range e.svc.ListConflicts("") {
		if c.Topic == topic {
			cp := c
			return &cp
		}
	}
	return nil
}

func (e *engine) phaseIngest() {
	e.vc.Advance(time.Minute)
	bad, err := e.svc.IngestSession(badSession())
	if err != nil {
		e.check("ingest-bad-session", "异常批次可导入并逐条审计", false, err.Error())
	} else {
		codes := map[string]int{}
		for _, f := range bad.Rejected {
			codes[f.Code]++
		}
		e.check("ingest-bad-session", "异常条目产生 2 条 invalid_item 失败记录",
			len(bad.Rejected) == 2 && codes[memory.CodeInvalidInput] == 2,
			fmt.Sprintf("rejected=%d codes=%v", len(bad.Rejected), codes))
	}

	for _, in := range narrativeSessions() {
		e.vc.Advance(2 * time.Minute)
		res, err := e.svc.IngestSession(in)
		if err != nil {
			e.check("ingest-"+in.SessionID, "导入会话 "+in.SessionID, false, err.Error())
			continue
		}
		e.check("ingest-"+in.SessionID, "导入会话 "+in.SessionID+"（新建 "+fmt.Sprint(len(res.Created))+"，去重 "+fmt.Sprint(len(res.Deduped))+"，冲突 "+fmt.Sprint(len(res.ConflictIDs))+"）",
			len(res.Rejected) == 0, fmt.Sprintf("accepted=%d created=%d deduped=%d conflicts=%d", res.Accepted, len(res.Created), len(res.Deduped), len(res.ConflictIDs)))
	}

	snap, err := e.svc.CreateSnapshot("01-after-ingest")
	e.check("snapshot-after-ingest", "导入后历史快照已写入", err == nil && snap != nil && len(snap.Refs) == 15,
		fmt.Sprintf("refs=%d err=%v", len(snap.Refs), err))
}
