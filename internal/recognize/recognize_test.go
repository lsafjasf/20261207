package recognize

import (
	"testing"

	"notescribe/internal/model"
)

func TestRankCandidatesUsesContextBigram(t *testing.T) {
	base := []model.Candidate{
		{Value: "record", Confidence: 0.55, Source: "abbreviation-dict"},
		{Value: "recognize", Confidence: 0.3, Source: "context-lm"},
	}
	// 上文为 meeting 时，"meeting record" bigram 应把 record 推到第一。
	ranked := RankCandidates("rec", base, []string{"meeting"}, 1)
	if ranked[0].Value != "record" {
		t.Fatalf("expected record first, got %q (score %.2f)", ranked[0].Value, ranked[0].Confidence)
	}
	if ranked[0].Confidence <= base[0].Confidence {
		t.Fatalf("expected context bonus to raise confidence: %+v", ranked)
	}

	// 无上下文时仍按原始置信度排序。
	plain := RankCandidates("rec", base, nil, 0)
	if plain[0].Value != "record" {
		t.Fatalf("expected record first without context, got %q", plain[0].Value)
	}
}

func TestRecognizeProducesCandidatesAndFailures(t *testing.T) {
	eng := NewEngine()
	sample := Samples()[0]
	page := model.Page{ID: "page-test", Stage: model.StageIngest}
	res := eng.Recognize(page, sample, nil, 1)

	if len(res.Words) == 0 {
		t.Fatal("expected recognized words")
	}
	failed := 0
	multiCandidate := 0
	for _, w := range res.Words {
		if w.Status == model.StatusFailed {
			failed++
			if w.InkRegionPath == "" && w.BBox.Width == 0 {
				t.Fatalf("failed word must keep bbox: %+v", w)
			}
		}
		if len(w.Candidates) > 1 {
			multiCandidate++
		}
		if w.RecognitionVer != 1 || w.Source != SourceMock {
			t.Fatalf("missing version/source: %+v", w)
		}
	}
	if failed == 0 {
		t.Fatal("expected at least one illegible failure word")
	}
	if multiCandidate == 0 {
		t.Fatal("expected ambiguous tokens to have multiple candidates")
	}
	if len(res.Failures) != failed {
		t.Fatalf("failures %d != failed words %d", len(res.Failures), failed)
	}
}

func TestRecognizeSkipsConfirmedWords(t *testing.T) {
	eng := NewEngine()
	sample := Samples()[1]
	page := model.Page{ID: "page-mixed"}
	first := eng.Recognize(page, sample, nil, 1)
	var confirmed model.Word
	for _, w := range first.Words {
		if w.Status != model.StatusFailed {
			confirmed = w
			confirmed.Status = model.StatusConfirmed
			confirmed.Selected = w.Candidates[0].Value
			break
		}
	}
	second := eng.Recognize(page, sample, []model.Word{confirmed}, 2)
	for _, w := range second.Words {
		if w.Token == confirmed.Token {
			t.Fatalf("confirmed token %q must not be re-recognized", confirmed.Token)
		}
	}
}

func TestSamplesContainScribbleAndMixedKinds(t *testing.T) {
	kinds := map[string]bool{}
	for _, sm := range Samples() {
		kinds[sm.Kind] = true
		if len(sm.Tokens) < 3 {
			t.Fatalf("sample %s too small", sm.Kind)
		}
	}
	if !kinds["scribble"] || !kinds["mixed"] {
		t.Fatalf("missing required sample kinds: %v", kinds)
	}
}
