package extract

import (
	"testing"

	"whiteboardgraph/internal/models"
)

func TestExtractDeterministicForSameImage(t *testing.T) {
	image := []byte("whiteboard-photo-bytes")

	first := Extract(image, "a.png", Options{})
	second := Extract(image, "other-name.png", Options{})

	if len(first.Nodes) != len(second.Nodes) || len(first.Edges) != len(second.Edges) {
		t.Fatal("same image must yield identical structure regardless of file name")
	}
	for i := range first.Nodes {
		if first.Nodes[i].Label != second.Nodes[i].Label ||
			first.Nodes[i].BBox != second.Nodes[i].BBox {
			t.Fatalf("node %d differs between runs", i)
		}
	}
	for i := range first.Edges {
		if first.Edges[i].DirectionConfident != second.Edges[i].DirectionConfident ||
			first.Edges[i].FromRef != second.Edges[i].FromRef {
			t.Fatalf("edge %d differs between runs", i)
		}
	}

	other := Extract([]byte("different-photo"), "b.png", Options{})
	if len(other.Nodes) == len(first.Nodes) && other.Nodes[0].Label == first.Nodes[0].Label &&
		other.Nodes[0].BBox == first.Nodes[0].BBox {
		t.Fatal("different images should generally produce different mock output")
	}
}

func TestInjectedDetectionsHonored(t *testing.T) {
	det := RawExtraction{
		Nodes: []RawNode{{Ref: "n0", Label: "自定义",
			BBox: models.BBox{X: 1, Y: 2, Width: 3, Height: 4}}},
		Edges: []RawEdge{{Ref: "e0", FromRef: "n0", ToRef: "n0", DirectionConfident: true}},
	}
	out := Extract([]byte("x"), "x.png", Options{Detections: &det})
	if len(out.Nodes) != 1 || out.Nodes[0].Label != "自定义" {
		t.Fatalf("injected detections not honored: %+v", out)
	}
}
