package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"adr-service/internal/adr"
	"adr-service/internal/mocksummary"
	"adr-service/internal/store"
)

func newTestServer(t *testing.T) (*httptest.Server, *adr.Service) {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := adr.NewService(st, mocksummary.New())
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(svc).Handler())
	t.Cleanup(srv.Close)
	return srv, svc
}

func postJSON(t *testing.T, url string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	res, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func TestEndToEndWorkflow(t *testing.T) {
	srv, _ := newTestServer(t)
	base := srv.URL

	status, created := postJSON(t, base+"/decisions", adr.CreateInput{
		ID: "adr-0001", Title: "Choose queue", Context: "need async",
		Decision: "Kafka", Consequences: "ops cost", Status: adr.StatusAccepted,
		Options: []Option{{ID: "o1", Name: "Kafka", Chosen: true}, {ID: "o2", Name: "SQS"}},
	})
	if status != http.StatusCreated {
		t.Fatalf("create status = %d body=%v", status, created)
	}

	// Reference must include the referenced decision's status.
	postJSON(t, base+"/decisions", adr.CreateInput{
		ID: "adr-0002", Title: "Consumer", Status: adr.StatusAccepted, References: []string{"adr-0001"},
	})
	res, _ := http.Get(base + "/decisions/adr-0002/references")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("references status = %d", res.StatusCode)
	}
	var refs []map[string]any
	json.NewDecoder(res.Body).Decode(&refs)
	res.Body.Close()
	if refs[0]["status"] != string(adr.StatusAccepted) {
		t.Fatalf("reference status missing: %v", refs)
	}

	// Batch with one failure: missing decision is recorded, valid item applied.
	status, batch := postJSON(t, base+"/batches", adr.BatchInput{
		Source: "review.json",
		Items: []adr.BatchItem{
			{DecisionID: "adr-0001", Action: "deprecate", Reason: "migrated"},
			{DecisionID: "adr-nope", Action: "conclude"},
		},
	})
	if status != http.StatusCreated || batch["status"] != "partial" {
		t.Fatalf("batch response wrong: %d %v", status, batch)
	}

	// Deprecated decision still reachable via history link.
	res, _ = http.Get(base + "/decisions/adr-0001/history")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("deprecated history must stay accessible, got %d", res.StatusCode)
	}
	res.Body.Close()

	// Graph endpoint renders version nodes.
	res, _ = http.Get(base + "/graph")
	if res.StatusCode != http.StatusOK {
		t.Fatalf("graph status = %d", res.StatusCode)
	}
	var graph map[string]any
	json.NewDecoder(res.Body).Decode(&graph)
	res.Body.Close()
	if len(graph["nodes"].([]any)) == 0 {
		t.Fatal("graph should contain nodes")
	}
}

// Option alias to avoid importing adr twice for the request struct literal.
type Option = adr.Option
