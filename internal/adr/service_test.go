package adr

import (
	"testing"

	"adr-service/internal/store"
)

type fakeSummarizer struct{}

func (fakeSummarizer) Summarize(opt Option) string {
	return "fake summary: " + opt.Name
}

func newTestService(t *testing.T) *Service {
	t.Helper()
	st, err := store.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc, err := NewService(st, fakeSummarizer{})
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func baseCreate(id string, refs ...string) CreateInput {
	return CreateInput{
		ID: id, Title: "T", Context: "C", Decision: "D", Consequences: "Q",
		Status: StatusAccepted, References: refs,
		Options: []Option{
			{ID: "o1", Name: "Option One", Pros: "fast", Cons: "costly", Chosen: true},
			{ID: "o2", Name: "Option Two", Risk: "lock-in"},
		},
	}
}

func TestCreateAndMockSummary(t *testing.T) {
	svc := newTestService(t)
	d, err := svc.Create(baseCreate("adr-0001"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Current != 1 || len(d.Versions) != 1 {
		t.Fatalf("unexpected current/versions: %d/%d", d.Current, len(d.Versions))
	}
	snap := d.Versions[0]
	if snap.Options[0].Summary == "" || snap.Options[1].Summary == "" {
		t.Fatal("local mock summary was not attached to options")
	}
}

func TestReferenceShowsCurrentStatus(t *testing.T) {
	svc := newTestService(t)
	if _, err := svc.Create(baseCreate("adr-0001")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(baseCreate("adr-0002", "adr-0001")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Deprecate("adr-0001", "replaced by new platform"); err != nil {
		t.Fatal(err)
	}

	views, err := svc.References("adr-0002")
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 1 || views[0].ID != "adr-0001" {
		t.Fatalf("unexpected references: %+v", views)
	}
	if views[0].Status != StatusDeprecated || !views[0].Historical {
		t.Fatalf("reference must surface deprecated status: %+v", views[0])
	}
}

func TestGraphTracksVersionsAndReferenceEdges(t *testing.T) {
	svc := newTestService(t)
	svc.Create(baseCreate("adr-0001"))
	svc.Create(baseCreate("adr-0002", "adr-0001"))
	if _, err := svc.Update("adr-0002", UpdateInput{
		Title: "T2", Context: "C", Decision: "D2", Consequences: "Q",
		Status: StatusAccepted, References: []string{"adr-0001"},
	}); err != nil {
		t.Fatal(err)
	}

	g := svc.Graph()
	if len(g.Nodes) != 3 {
		t.Fatalf("want 3 version nodes, got %d", len(g.Nodes))
	}
	var revision, refs int
	for _, e := range g.Edges {
		switch e.Type {
		case "revision":
			revision++
		case "references":
			refs++
			if e.Status != StatusAccepted {
				t.Fatalf("reference edge missing target status: %+v", e)
			}
		}
	}
	if revision != 1 || refs != 2 {
		t.Fatalf("want 1 revision edge and 2 reference edges, got %d/%d", revision, refs)
	}
}
