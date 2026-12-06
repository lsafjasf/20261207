package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"taskmemory/internal/memory"
	"taskmemory/internal/mock"
	"taskmemory/internal/persistence"
)

type clock struct{ t time.Time }

func (c *clock) now() time.Time      { return c.t }
func (c *clock) add(d time.Duration) { c.t = c.t.Add(d) }

func testConfig(t *testing.T, c *clock, retain time.Duration) Config {
	dir := t.TempDir()
	return Config{
		CheckpointPath: filepath.Join(dir, "checkpoint.json"),
		RecoveryPath:   filepath.Join(dir, "recovery.json"),
		ArchivePath:    filepath.Join(dir, "archive.json"),
		Policy: memory.RetentionPolicy{
			RetainCompleted:     retain,
			CompactionThreshold: 5,
			MaxEntries:          3,
		},
		Now: c.now,
	}
}

func TestServiceRestartReplayAndLateRejection(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)}
	cfg := testConfig(t, c, time.Minute)

	// Process 1: ingest whole script and complete task-A.
	svc := New(cfg, mock.New(mock.DefaultScript()))
	for {
		_, _, err := svc.IngestMock()
		if err == mock.ErrExhausted {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Complete("task-A"); err != nil {
		t.Fatal(err)
	}

	// Process 2: recover from the checkpoint file.
	svc2 := New(cfg, mock.New(mock.DefaultScript()))
	if err := svc2.Recover(); err != nil {
		t.Fatalf("recover: %v", err)
	}
	task, citations, ok := svc2.Task("task-A")
	if !ok {
		t.Fatal("task-A not recovered")
	}
	if task.Status != memory.StatusComplete {
		t.Fatalf("recovered status = %s, want complete", task.Status)
	}
	if task.Checkpoint == nil || len(citations) != 5 {
		t.Fatalf("recovered checkpoint/citations wrong: citations=%d", len(citations))
	}

	// Replayed run-2 messages are all duplicates and cannot mutate facts.
	svc2.RewindMock()
	dupes := 0
	for {
		_, res, err := svc2.IngestMock()
		if err == mock.ErrExhausted {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if res.Status == memory.StatusDuplicate {
			dupes++
		}
	}
	if dupes != len(mock.DefaultScript()) {
		t.Fatalf("duplicates = %d, want %d", dupes, len(mock.DefaultScript()))
	}

	// Retention passes: sweep archives and tombstones task-A.
	c.add(2 * time.Minute)
	archived, err := svc2.Sweep()
	if err != nil || len(archived) != 1 {
		t.Fatalf("sweep archived=%d err=%v", len(archived), err)
	}
	res, err := svc2.Submit(memory.Message{MsgID: "late", TaskID: "task-A", Kind: memory.KindFact, Source: "s"})
	if err != nil || res.Status != memory.StatusLateRejected {
		t.Fatalf("late post-sweep status=%s err=%v", res.Status, err)
	}
}

func TestCorruptCheckpointAbortsRecovery(t *testing.T) {
	c := &clock{t: time.Now()}
	cfg := testConfig(t, c, time.Minute)
	svc := New(cfg, mock.New(mock.DefaultScript()))
	if _, _, err := svc.IngestMock(); err != nil {
		t.Fatal(err)
	}

	// Corrupt the checkpoint payload outside the service.
	raw, _ := readFile(cfg.CheckpointPath)
	var env map[string]any
	_ = json.Unmarshal(raw, &env)
	env["checksum"] = "0000000000000000"
	forged, _ := json.MarshalIndent(env, "", "  ")
	_ = writeFile(cfg.CheckpointPath, forged)

	fresh := New(cfg, mock.New(mock.DefaultScript()))
	if err := fresh.Recover(); !errorsIs(err, persistence.ErrChecksum) {
		t.Fatalf("recovery err = %v, want ErrChecksum", err)
	}
}

func TestHTTPEnvelopeVersionAndCitations(t *testing.T) {
	c := &clock{t: time.Now()}
	cfg := testConfig(t, c, time.Minute)
	svc := New(cfg, mock.New(mock.DefaultScript()))
	handler := svc.Handler()

	// Drive enough facts into task-A to force a compaction checkpoint.
	for i := 0; i < 6; i++ {
		req := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(
			`{"msg_id":"h`+itoa(i)+`","task_id":"task-A","run":1,"kind":"fact","source":"src-`+itoa(i)+`","content":"c`+itoa(i)+`"}`))
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("submit %d code=%d body=%s", i, rec.Code, rec.Body.String())
		}
		var resp Response
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		if resp.ServiceVersion != ServiceVersion || resp.GoVersion == "" || resp.SchemaVersion != memory.SchemaVersion {
			t.Fatalf("envelope metadata wrong: %+v", resp)
		}
	}

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/tasks/task-A", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("task code=%d", rec.Code)
	}
	var resp Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(resp.Data)
	var view TaskView
	if err := json.Unmarshal(data, &view); err != nil {
		t.Fatal(err)
	}
	if view.Task.Checkpoint == nil || len(view.Citations) != 5 {
		t.Fatalf("citations = %d, want 5; checkpoint=%v", len(view.Citations), view.Task.Checkpoint)
	}

	// Completion then late write yields 409.
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/tasks/task-A/complete", nil))
	lateReq := httptest.NewRequest(http.MethodPost, "/v1/messages", strings.NewReader(
		`{"msg_id":"late","task_id":"task-A","kind":"fact","source":"s","content":"x"}`))
	lateRec := httptest.NewRecorder()
	handler.ServeHTTP(lateRec, lateReq)
	if lateRec.Code != http.StatusConflict {
		t.Fatalf("late write code=%d, want 409", lateRec.Code)
	}
}

func TestHealthEnvelope(t *testing.T) {
	c := &clock{t: time.Now()}
	svc := New(testConfig(t, c, time.Minute), mock.New(nil))
	rec := httptest.NewRecorder()
	svc.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("health code=%d", rec.Code)
	}
	var resp Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.ServiceVersion == "" || resp.SchemaVersion != memory.SchemaVersion {
		t.Fatalf("health envelope wrong: %+v", resp)
	}
}

func TestMockExhaustionAndRewindOverHTTP(t *testing.T) {
	c := &clock{t: time.Now()}
	src := mock.New([]memory.Message{
		{MsgID: "x1", TaskID: "task-X", Kind: memory.KindFact, Source: "src"},
	})
	svc := New(testConfig(t, c, time.Minute), src)
	handler := svc.Handler()

	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodPost, "/v1/mock/ingest", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("first ingest code=%d", first.Code)
	}

	exhausted := httptest.NewRecorder()
	handler.ServeHTTP(exhausted, httptest.NewRequest(http.MethodPost, "/v1/mock/ingest", nil))
	if exhausted.Code != http.StatusOK {
		t.Fatalf("exhausted code=%d, want 200 with JSON body", exhausted.Code)
	}
	var resp Response
	if err := json.Unmarshal(exhausted.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Status != "exhausted" {
		t.Fatalf("status=%s, want exhausted", resp.Status)
	}

	rewind := httptest.NewRecorder()
	handler.ServeHTTP(rewind, httptest.NewRequest(http.MethodPost, "/v1/mock/rewind", nil))
	var rr Response
	if err := json.Unmarshal(rewind.Body.Bytes(), &rr); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(rr.Data)
	var body struct {
		Run int `json:"run"`
	}
	_ = json.Unmarshal(data, &body)
	if body.Run != 2 {
		t.Fatalf("rewind run=%d, want 2", body.Run)
	}

	replay := httptest.NewRecorder()
	handler.ServeHTTP(replay, httptest.NewRequest(http.MethodPost, "/v1/mock/ingest", nil))
	var rep Response
	if err := json.Unmarshal(replay.Body.Bytes(), &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Status != memory.StatusDuplicate {
		t.Fatalf("replay status=%s, want duplicate", rep.Status)
	}
}
