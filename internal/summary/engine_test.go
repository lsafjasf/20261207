package summary

import (
	"testing"
	"time"

	"speakerdesk/domain"
)

func utterance(id, spID string, text string, start, end int64, assigned bool) domain.Utterance {
	u := domain.Utterance{ID: id, Text: text, StartMs: start, EndMs: end}
	if assigned {
		u.Anchor = domain.Anchor{SpeakerID: spID, Status: domain.AnchorAssigned}
	} else {
		u.Anchor = domain.Anchor{Status: domain.AnchorUnassigned}
	}
	return u
}

func TestIncrementalRecomputeOnlyDirty(t *testing.T) {
	now := time.Now
	e := New(now)
	speakers := map[string]domain.Speaker{
		"sp-a": {ID: "sp-a", Name: "A"},
		"sp-b": {ID: "sp-b", Name: "B"},
	}
	utterances := []domain.Utterance{
		utterance("u1", "sp-a", "one two three", 0, 1000, true),
		utterance("u2", "sp-b", "four five", 0, 500, true),
		utterance("u3", "", "no owner", 0, 200, false),
	}
	e.Rebuild(utterances, speakers)

	// u1 从 sp-a 改派到 sp-b：只有两个脏说话人重算。
	utterances[0] = utterance("u1", "sp-b", "one two three", 0, 1000, true)
	e.MarkDirty("sp-a", "sp-b")
	recomputed := e.RecomputeDirty(utterances, speakers)
	if len(recomputed) != 2 {
		t.Fatalf("应只重算 2 个受影响说话人，实际 %v", recomputed)
	}
	if e.Get("sp-a") != nil {
		t.Fatal("sp-a 失去唯一句子后摘要应被移除")
	}
	got := e.Get("sp-b")
	if got == nil || got.Utterances != 2 || got.Words != 5 || got.TotalMs != 1500 {
		t.Fatalf("sp-b 摘要异常: %+v", got)
	}
}

func TestRebuildAggregates(t *testing.T) {
	e := New(time.Now)
	speakers := map[string]domain.Speaker{"sp-a": {ID: "sp-a", Name: "A"}}
	utterances := []domain.Utterance{
		utterance("u1", "sp-a", "hello world", 0, 1000, true),
		utterance("u2", "sp-a", "again", 1000, 1500, true),
	}
	e.Rebuild(utterances, speakers)
	got := e.Get("sp-a")
	if got == nil || got.Utterances != 2 || got.Words != 3 || got.TotalMs != 1500 {
		t.Fatalf("聚合结果异常: %+v", got)
	}
}
