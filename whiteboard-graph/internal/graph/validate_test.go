package graph

import (
	"testing"

	"whiteboardgraph/internal/models"
)

func node(id string, status models.Status) *models.Node {
	return &models.Node{ID: id, SourceRef: id, Label: id, Status: status}
}

func edge(id, from, to string, status models.Status) *models.Edge {
	return &models.Edge{
		ID: id, SourceRef: id, Status: status,
		From: models.EdgeEndpoint{NodeID: from},
		To:   models.EdgeEndpoint{NodeID: to},
	}
}

func warningCodes(ws []models.Warning) map[string]bool {
	out := map[string]bool{}
	for _, w := range ws {
		out[w.Code] = true
	}
	return out
}

func TestValidateDetectsCycle(t *testing.T) {
	board := &models.Board{
		Nodes: []*models.Node{node("a", models.StatusConfirmed), node("b", models.StatusPending)},
		Edges: []*models.Edge{
			edge("e1", "a", "b", models.StatusConfirmed),
			edge("e2", "b", "a", models.StatusPending),
		},
	}

	codes := warningCodes(Validate(board))
	if !codes["cycle"] {
		t.Fatalf("expected cycle warning, got %v", codes)
	}
}

func TestValidateDetectsDanglingEdge(t *testing.T) {
	board := &models.Board{
		Nodes: []*models.Node{node("a", models.StatusConfirmed)},
		Edges: []*models.Edge{edge("e1", "a", "ghost", models.StatusPending)},
	}

	codes := warningCodes(Validate(board))
	if !codes["dangling_edge"] {
		t.Fatalf("expected dangling_edge warning, got %v", codes)
	}
}

func TestValidateCleanGraph(t *testing.T) {
	board := &models.Board{
		Nodes: []*models.Node{node("a", models.StatusConfirmed), node("b", models.StatusConfirmed)},
		Edges: []*models.Edge{edge("e1", "a", "b", models.StatusConfirmed)},
	}

	if ws := Validate(board); len(ws) != 0 {
		t.Fatalf("expected no warnings, got %+v", ws)
	}
}

func TestValidateRejectedObjectsIgnored(t *testing.T) {
	stale := node("c", models.StatusPending)
	stale.Stale = true
	board := &models.Board{
		Nodes: []*models.Node{node("a", models.StatusConfirmed), stale},
		Edges: []*models.Edge{
			edge("e1", "a", "c", models.StatusRejected),
		},
	}

	codes := warningCodes(Validate(board))
	if codes["dangling_edge"] {
		t.Fatal("rejected edge must not produce a dangling warning")
	}
	if !codes["stale_node"] {
		t.Fatal("stale node should still be surfaced")
	}
}
