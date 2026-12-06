package candidate

import (
	"testing"
	"time"

	"speakerdesk/domain"
	"speakerdesk/internal/anchor"
)

func TestGenerateSourcesAndLowConfidence(t *testing.T) {
	now := time.Now
	m := New(now)
	m.RegisterVoice("sp-alice", []float64{1, 0, 0})
	m.RegisterVoice("sp-bob", []float64{0, 1, 0})

	st := anchor.New()
	st.AddSpeaker(domain.Speaker{ID: "sp-alice", Name: "Alice"})
	st.AddSpeaker(domain.Speaker{ID: "sp-bob", Name: "Bob"})
	st.Ingest([]domain.Segment{
		{ID: "u1", Text: "你好", StartMs: 0, EndMs: 1000},
		{ID: "u2", Text: "世界", StartMs: 1050, EndMs: 2000},
	}, time.Now())

	// u1 已归属 Alice，u2 与其邻接 -> overlap 候选。
	if _, _, err := st.Reassign("u1", "sp-alice", domain.SourceManual, 0.95, time.Now()); err != nil {
		t.Fatal(err)
	}

	m.BindSegmentVoice("u2", []float64{0.5, 0.5, 0.45}) // 归一化后最高相似度约 0.59，低于 0.6
	m.AddManualHint("u2", "sp-bob")

	us := st.List()
	var target domain.Utterance
	for _, u := range us {
		if u.ID == "u2" {
			target = u
		}
	}
	res := m.Generate(target, st.Speakers(), us)

	if len(res.Candidates) == 0 {
		t.Fatal("应至少生成声纹/重叠/人工候选")
	}
	sourceSeen := map[domain.CandidateSource]bool{}
	for _, c := range res.Candidates {
		if c.Status != domain.CandPending {
			t.Fatalf("mock 候选必须保持 pending: %+v", c)
		}
		sourceSeen[c.Source] = true
	}
	if !sourceSeen[domain.SourceVoiceprint] || !sourceSeen[domain.SourceOverlap] || !sourceSeen[domain.SourceManual] {
		t.Fatalf("三类来源都应出现: %v", sourceSeen)
	}
	if !res.LowConfidence {
		t.Fatal("存在低于阈值的声纹候选时应标记 LowConfidence")
	}

	manual := pickCandidate(res, domain.SourceManual)
	if manual == nil || manual.SpeakerID != "sp-bob" || manual.Confidence < domain.LowConfidenceThreshold {
		t.Fatalf("人工候选异常: %+v", manual)
	}
}

func pickCandidate(res Result, src domain.CandidateSource) *domain.Candidate {
	for i := range res.Candidates {
		if res.Candidates[i].Source == src {
			return &res.Candidates[i]
		}
	}
	return nil
}

func TestVoiceprintFloorDropsNoise(t *testing.T) {
	m := New(time.Now)
	m.RegisterVoice("sp1", []float64{1, 0})
	m.BindSegmentVoice("u1", []float64{0.1, 0.99}) // 与 sp1 相似度很低
	st := anchor.New()
	st.AddSpeaker(domain.Speaker{ID: "sp1", Name: "A"})
	st.Ingest([]domain.Segment{{ID: "u1", Text: "x", StartMs: 0, EndMs: 1}}, time.Now())

	res := m.Generate(st.List()[0], st.Speakers(), st.List())
	for _, c := range res.Candidates {
		if c.Source == domain.SourceVoiceprint {
			t.Fatalf("低于 floor 的声纹候选应被丢弃: %+v", c)
		}
	}
}
