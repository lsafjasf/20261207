package graph

import (
	"testing"
	"time"

	"whiteboardgraph/internal/extract"
	"whiteboardgraph/internal/models"
)

func sampleRun(number int) *models.Run {
	return &models.Run{
		ID:      runID(number),
		Number:  number,
		Version: extract.Version,
		At:      time.Date(2026, 12, 7, 10, number, 0, 0, time.UTC),
		Status:  "merged",
	}
}

func runID(n int) string {
	return "run-000" + string(rune('0'+n))
}

func rawGraph() extract.RawExtraction {
	box := func(x, y int) models.BBox {
		return models.BBox{X: x, Y: y, Width: 100, Height: 60}
	}
	return extract.RawExtraction{
		Nodes: []extract.RawNode{
			{Ref: "n0", Label: "开始", Candidates: []string{"开始", "启动"},
				BBox: box(0, 0), Text: models.TextRegion{Label: "开始", BBox: box(0, 0), Score: 90}},
			{Ref: "n1", Label: "开发", Candidates: []string{"开发", "编码"},
				BBox: box(200, 0), Text: models.TextRegion{Label: "开发", BBox: box(200, 0), Score: 88}},
		},
		Edges: []extract.RawEdge{
			{Ref: "e0", FromRef: "n0", ToRef: "n1", DirectionConfident: false,
				FromAnchor: box(0, 0), ToAnchor: box(200, 0)},
		},
	}
}

func TestMergeAddsPendingObjects(t *testing.T) {
	board := &models.Board{ID: "b1", Nodes: []*models.Node{}, Edges: []*models.Edge{}}
	run := sampleRun(1)

	report := Merge(board, rawGraph(), run)

	if len(board.Nodes) != 2 || len(board.Edges) != 1 {
		t.Fatalf("got nodes=%d edges=%d", len(board.Nodes), len(board.Edges))
	}
	if got := board.Nodes[0].Status; got != models.StatusPending {
		t.Fatalf("new node status = %s, want pending", got)
	}
	edge := board.Edges[0]
	if !edge.Undeterminable || edge.Status != models.StatusPending {
		t.Fatalf("unknown-direction edge must stay pending, got %+v", edge)
	}
	if edge.Diff == nil || edge.Diff.RunID != run.ID {
		t.Fatalf("edge must retain run/diff metadata: %+v", edge.Diff)
	}
	if len(report.Added) != 3 {
		t.Fatalf("Added = %v, want 3 entries", report.Added)
	}
}

func TestReShootPreservesConfirmedNode(t *testing.T) {
	board := &models.Board{ID: "b1", Nodes: []*models.Node{}, Edges: []*models.Edge{}}
	Merge(board, rawGraph(), sampleRun(1))

	confirmed := board.Nodes[0]
	confirmed.Status = models.StatusConfirmed
	confirmed.Label = "人工确认名"

	second := rawGraph()
	second.Nodes[0].Label = "重新识别名"
	report := Merge(board, second, sampleRun(2))

	if confirmed.Label != "人工确认名" {
		t.Fatalf("confirmed label overwritten: %s", confirmed.Label)
	}
	if len(confirmed.Observations) != 2 {
		t.Fatalf("confirmed node should still receive observations, got %d",
			len(confirmed.Observations))
	}
	if !contains(report.Preserved, confirmed.ID) {
		t.Fatalf("confirmed node %s not listed as preserved: %v", confirmed.ID, report.Preserved)
	}
	if board.RunCounter == 0 {
		// sanity: run numbering handled by service, merge only reads runs
	}
}

func TestMissingNodeFlaggedStale(t *testing.T) {
	board := &models.Board{ID: "b1", Nodes: []*models.Node{}, Edges: []*models.Edge{}}
	Merge(board, rawGraph(), sampleRun(1))

	shrunk := rawGraph()
	shrunk.Nodes = shrunk.Nodes[:1]
	Merge(board, shrunk, sampleRun(2))

	if !board.Nodes[1].Stale {
		t.Fatal("node missing from second run must be flagged stale")
	}
}

func contains(list []string, v string) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}
