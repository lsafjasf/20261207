package revision

import (
	"path/filepath"
	"testing"
	"time"

	"speakerdesk/domain"
)

func TestAppendAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "revisions.json")
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	rev := domain.Revision{
		ID:            "rev-1",
		UtteranceID:   "u1",
		FromSpeakerID: "sp-a",
		ToSpeakerID:   "sp-b",
		FromStatus:    domain.AnchorAssigned,
		ToStatus:      domain.AnchorAssigned,
		Source:        domain.SourceManual,
		Reason:        "人工改派",
		Actor:         "alice",
		CreatedAt:     time.Now(),
	}
	if err := s.Append(rev); err != nil {
		t.Fatal(err)
	}

	reloaded, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.List()
	if len(got) != 1 || got[0].FromSpeakerID != "sp-a" || got[0].ToSpeakerID != "sp-b" {
		t.Fatalf("修订持久化内容异常，旧值必须保留: %+v", got)
	}
}
