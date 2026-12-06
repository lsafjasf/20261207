package extract

import (
	"testing"
	"time"

	"voicetask/internal/domain"
)

func contacts() []domain.Contact {
	return []domain.Contact{
		{ID: "c1", Name: "王敏", Aliases: []string{"王"}},
		{ID: "c2", Name: "李航", Aliases: []string{"李"}},
	}
}

func TestDeadlinePatterns(t *testing.T) {
	ref := time.Date(2026, 12, 7, 9, 0, 0, 0, time.Local) // 周一
	cases := []struct {
		text string
		want string
	}{
		{"明天 交报告", "2026-12-08"},
		{"后天 交报告", "2026-12-09"},
		{"大后天 交报告", "2026-12-10"},
		{"下周三 前 完成", "2026-12-16"},
		{"12月25日 交付", "2026-12-25"},
		{"月底 前 结账", "2026-12-31"},
	}
	svc := New(contacts())
	for _, tc := range cases {
		ut := domain.Utterance{Text: tc.text, Confidence: 1}
		items := svc.Extract(ut, nil, ref)
		var got string
		for _, item := range items {
			if item.Kind == domain.KindDeadline {
				got = item.Value.DueDate.Date
			}
		}
		if got != tc.want {
			t.Errorf("text=%q want %s got %q", tc.text, tc.want, got)
		}
	}
}

func TestHedgeWordLowersDeadlineConfidence(t *testing.T) {
	ref := time.Date(2026, 12, 7, 9, 0, 0, 0, time.Local)
	svc := New(contacts())

	plain := svc.Extract(domain.Utterance{Text: "明天 交报告", Confidence: 1}, nil, ref)
	hedged := svc.Extract(domain.Utterance{Text: "大概 明天 交报告", Confidence: 1}, nil, ref)

	var plainConf, hedgedConf float64
	for _, item := range plain {
		if item.Kind == domain.KindDeadline {
			plainConf = item.Confidence
		}
	}
	for _, item := range hedged {
		if item.Kind == domain.KindDeadline {
			hedgedConf = item.Confidence
		}
	}
	if !(hedgedConf < plainConf) {
		t.Fatalf("hedged confidence %.2f should be below plain %.2f", hedgedConf, plainConf)
	}
	if hedgedConf < DeadlineAutoThreshold {
		t.Fatalf("hedged explicit date should stay reviewable, got %.2f", hedgedConf)
	}
}

func TestAssigneeCandidatesAndAutoThreshold(t *testing.T) {
	ref := time.Date(2026, 12, 7, 9, 0, 0, 0, time.Local)
	svc := New(contacts())

	items := svc.Extract(domain.Utterance{
		Text: "请 王敏 明天 完成 评审", Confidence: 0.98,
	}, nil, ref)
	var assignee *domain.ExtractedItem
	for _, item := range items {
		if item.Kind == domain.KindAssignee {
			assignee = item
		}
	}
	if assignee == nil {
		t.Fatal("assignee item expected")
	}
	if !assignee.AutoEligible || assignee.Value.Assignee.Candidates[0].ContactID != "c1" {
		t.Fatalf("full-name match should be auto eligible: %+v", assignee)
	}

	// 低置信 token + 近音备选：候选保留但不能自动指派。
	low := svc.Extract(domain.Utterance{Text: "请 王 跟进", Confidence: 0.5}, []domain.UncertainToken{
		{Text: "王", Confidence: 0.5, Alternatives: []string{"汪", "黄"}},
	}, ref)
	for _, item := range low {
		if item.Kind == domain.KindAssignee && item.AutoEligible {
			t.Fatalf("low-confidence assignee must not be auto eligible: %+v", item)
		}
	}
}
