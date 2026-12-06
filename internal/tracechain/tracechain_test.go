package tracechain

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func fixturePath(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test file")
	}
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "testdata", "mock_traces.json")
}

func buildReport(t *testing.T) *Report {
	t.Helper()
	ds, err := LoadDataset(fixturePath(t))
	if err != nil {
		t.Fatalf("LoadDataset: %v", err)
	}
	report, err := Build(ds)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return report
}

func TestCanonicalID(t *testing.T) {
	cases := map[string]string{
		"TRACE-ORDER-01":     "trace-order-01",
		"SPAN-CALL-B":        "span-call-b",
		"Trace-Uncertain-02": "trace-uncertain-02",
		"span-notify":        "span-notify",
		"  SPAN-X ":          "span-x",
	}
	for raw, want := range cases {
		if got := CanonicalID(raw); got != want {
			t.Errorf("CanonicalID(%q)=%q want %q", raw, got, want)
		}
	}
}

func TestBuildCountsAndSchema(t *testing.T) {
	r := buildReport(t)
	c := r.Summary.Counts
	want := Counts{
		Records: 22, Fragments: 2, Spans: 20, Edges: 19,
		ResolvedEdges: 17, UnresolvedEdges: 2, RetryChains: 2,
		ConcurrencyIntervals: 22, OverlapObservations: 31,
		ProximityObservations: 14, CrossTraceObservations: 80,
		MissingSpans: 2, Uncertainties: 4, Issues: 13, FailedSpans: 5,
		DuplicateMergedRecords: 1, IdentifierObservations: 68, IdentifierChanges: 47,
	}
	if c != want {
		t.Errorf("counts mismatch:\n got=%+v\nwant=%+v", c, want)
	}
	if got := r.Replay.TotalSteps; got != 24 || len(r.Replay.Steps) != 24 {
		t.Errorf("replay steps: total=%d len=%d", got, len(r.Replay.Steps))
	}
	if r.Identifiers.TotalIdentifierObservations != 68 || r.Identifiers.ChangedCount != 47 {
		t.Errorf("identifier doc counts wrong: %d/%d", r.Identifiers.TotalIdentifierObservations, r.Identifiers.ChangedCount)
	}
	if r.Anomalies.IssueCount != 13 || len(r.Anomalies.Issues) != 13 {
		t.Errorf("anomaly issues wrong: count=%d len=%d", r.Anomalies.IssueCount, len(r.Anomalies.Issues))
	}
}

func TestReplayOrderAndActions(t *testing.T) {
	r := buildReport(t)
	steps := r.Replay.Steps
	for i, st := range steps {
		if st.ArrivalSeq != i {
			t.Fatalf("step %d has arrivalSeq %d", i, st.ArrivalSeq)
		}
	}
	bySeq := map[int]*ReplayStep{}
	for _, st := range steps {
		bySeq[st.ArrivalSeq] = st
	}
	checks := []struct {
		seq    int
		action string
		spanID string
		count  int
	}{
		{0, "created", "span-notify", 1},
		{5, "fragment", "", 5},
		{8, "merged", "span-notify", 7},
		{10, "rejected", "", 8},
		{15, "fragment", "", 12},
		{23, "created", "span-clock-skew", 20},
	}
	for _, ch := range checks {
		st := bySeq[ch.seq]
		if st == nil {
			t.Errorf("missing step seq %d", ch.seq)
			continue
		}
		if st.Action != ch.action || st.SpanCountAfter != ch.count || st.SpanID != ch.spanID {
			t.Errorf("seq %d: action=%s span=%q count=%d; want %s %q %d",
				ch.seq, st.Action, st.SpanID, st.SpanCountAfter, ch.action, ch.spanID, ch.count)
		}
	}
}

func TestExplicitEdgesOnlyAndUncertainty(t *testing.T) {
	r := buildReport(t)
	for _, e := range r.Summary.Edges {
		if e.SourceField != "parentSpanId" && e.SourceField != "retryOf" {
			t.Fatalf("edge %s has non-explicit source %q", e.ID, e.SourceField)
		}
	}
	unresolved := map[string]bool{}
	for _, e := range r.Summary.Edges {
		if e.Status == "unresolved" {
			if !e.Uncertain || e.Note == "" {
				t.Errorf("unresolved edge %s missing uncertain/note", e.ID)
			}
			unresolved[e.ID] = true
		}
	}
	wantUnresolved := map[string]bool{
		"parent_child:span-fraud-gateway->span-fraud-01": true,
		"retry:span-job-a1->span-job-a2":                 true,
	}
	if len(unresolved) != len(wantUnresolved) {
		t.Fatalf("unresolved edges=%v want %v", unresolved, wantUnresolved)
	}
	for id := range wantUnresolved {
		if !unresolved[id] {
			t.Errorf("expected unresolved edge %s", id)
		}
	}
	for _, p := range r.Summary.ProximityObservations {
		if p.Inferred {
			t.Fatalf("proximity observation %s->%s must never be inferred", p.EarlierSpanID, p.LaterSpanID)
		}
	}
	for _, u := range r.Summary.Uncertainties {
		if u.ID == "" || len(u.RelatedIDs) == 0 {
			t.Errorf("uncertainty missing id/related: %+v", u)
		}
	}
	// The broken job retry chain must record the missing first attempt.
	var jobChain *RetryChain
	for _, ch := range r.Summary.RetryChains {
		if ch.RetryChainID == "rc-job-queue" {
			jobChain = ch
		}
	}
	if jobChain == nil || !jobChain.Broken || len(jobChain.MissingAttempts) != 1 {
		t.Fatalf("job retry chain not broken with one missing attempt: %+v", jobChain)
	}
}

func TestIdentifierResolutions(t *testing.T) {
	r := buildReport(t)
	var fraudParent *IdentifierObs
	for _, obs := range r.Identifiers.Identifiers {
		if obs.RecordID == "rec-fraud" && obs.Field == "parentSpanId" {
			fraudParent = obs
		}
	}
	if fraudParent == nil {
		t.Fatal("fraud parent identifier observation missing")
	}
	if fraudParent.Resolution != "reference_missing" || !fraudParent.Changed ||
		fraudParent.CanonicalValue != "span-fraud-gateway" {
		t.Errorf("fraud parent diff wrong: %+v", fraudParent)
	}
	rawTrace := 0
	for _, obs := range r.Identifiers.Identifiers {
		if obs.Field == "traceId" && obs.Changed && obs.Resolution == "trace_context" {
			rawTrace++
		}
	}
	if rawTrace != 22 {
		t.Errorf("traceId observations changed=%d want 22", rawTrace)
	}
}

func TestTimelineRenderingContract(t *testing.T) {
	r := buildReport(t)
	tl := r.QueryTimeline
	for _, want := range []string{
		"分布式调用链时间线摘要",
		"判定规则 Rules:",
		"TRACE trace-concurrent-03",
		"CI-022",
		"EXPLICIT PARENT TREE",
		"RETRY CHAINS",
		"EXPLICIT EDGES",
		"TIME OBSERVATIONS",
		"UNCERTAINTIES",
		"ANOMALIES & FAILURES",
		"结论 Contract",
		"[ERROR! CLOCK-SKEW!]",
		"⚠ time inversion:",
		"[DUP×2]",
		"[MISSING-PARENT?]",
	} {
		if !strings.Contains(tl, want) {
			t.Errorf("timeline missing contract fragment %q", want)
		}
	}
	if !strings.HasPrefix(r.ReplayOutput, "--------------------------------------------------------------------------------\n 回放步骤") {
		t.Error("replay output should start with the replay table banner")
	}
	if !strings.HasSuffix(r.ReplayOutput, "================================================================================\n") {
		t.Error("replay output should end with the timeline banner")
	}
}

func TestServerEndpoints(t *testing.T) {
	r := buildReport(t)
	handler := NewServeMux(r)
	server := httptest.NewServer(handler)
	defer server.Close()

	get := func(path string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	rec := get("/healthz")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"status": "ok"`) {
		t.Errorf("healthz: code=%d body=%s", rec.Code, rec.Body.String())
	}
	rec = get("/api/summary")
	if rec.Code != http.StatusOK {
		t.Fatalf("summary status %d", rec.Code)
	}
	var summary Summary
	if err := json.Unmarshal(rec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("summary json: %v", err)
	}
	if summary.Counts.Spans != 20 {
		t.Errorf("server summary spans=%d", summary.Counts.Spans)
	}
	rec = get("/api/traces/TRACE-ORDER-01/timeline")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "trace-order-01") {
		t.Errorf("trace timeline: code=%d body head=%s", rec.Code, rec.Body.String()[:min(200, len(rec.Body.String()))])
	}
	rec = get("/api/traces/nope/timeline")
	if rec.Code != http.StatusNotFound {
		t.Errorf("unknown trace timeline status=%d want 404", rec.Code)
	}
	req := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	postRec := httptest.NewRecorder()
	handler.ServeHTTP(postRec, req)
	if postRec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST /healthz status=%d want 405", postRec.Code)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
