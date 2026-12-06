package pipeline

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"voicetask/internal/domain"
	"voicetask/internal/extract"
)

func testContacts() []domain.Contact {
	return []domain.Contact{
		{ID: "c-wang", Name: "王敏", Aliases: []string{"王"}},
		{ID: "c-li", Name: "李航", Aliases: []string{"李"}},
		{ID: "c-zhang", Name: "张磊", Aliases: []string{"张"}},
	}
}

func fixedClock() (func() time.Time, *time.Time) {
	base := time.Date(2026, 12, 7, 10, 0, 0, 0, time.Local)
	cursor := base
	return func() time.Time {
		cursor = cursor.Add(time.Second)
		return cursor
	}, &base
}

func findItem(t *testing.T, sub *domain.Submission, kind domain.ItemKind) *domain.ExtractedItem {
	t.Helper()
	for _, item := range sub.Items {
		if item.Kind == kind {
			return item
		}
	}
	t.Fatalf("item kind %s not found", kind)
	return nil
}

func TestLowConfidenceAssigneeBlocksTaskAndKeepsEvidence(t *testing.T) {
	now, _ := fixedClock()
	p := New(testContacts(), t.TempDir())
	p.now = now

	// 四川口音 + 高噪声：单字人名 "王" 置信度被压低，不能自动指派。
	sub, merged, err := p.Ingest(VoiceRequest{
		AudioID: "a1", Speaker: domain.Speaker{ID: "spk1", Name: "小钱"},
		Range:  domain.AudioRange{StartMS: 0, EndMS: 5000},
		Accent: "sichuan", NoiseLevel: 0.9,
		PseudoText: "请 王 明天 前 完成 发布 评审",
	})
	if err != nil || merged {
		t.Fatalf("unexpected ingest: merged=%v err=%v", merged, err)
	}

	assignee := findItem(t, sub, domain.KindAssignee)
	if assignee.AutoEligible {
		t.Fatalf("low-confidence assignee must not be auto eligible, conf=%.2f", assignee.Confidence)
	}
	if len(assignee.Value.Assignee.Candidates) == 0 {
		t.Fatal("assignee candidates should be retained for review")
	}

	record, err := p.Finalize(sub.ID, "tester")
	if err != nil {
		t.Fatalf("finalize: %v", err)
	}
	if record.Blocked == nil || len(record.Blocked.Evidences) == 0 {
		t.Fatal("blocked evidence must be emitted for low-confidence contact")
	}
	if record.Task != nil {
		t.Fatal("task must not be created when low-confidence contact is unresolved")
	}

	paths, err := p.ListEmitted()
	if err != nil || len(paths) != 1 {
		t.Fatalf("expected one failure JSON, got %v (err=%v)", paths, err)
	}
	if filepath.Dir(paths[0]) != filepath.Join(p.OutDir(), "failures") {
		t.Fatalf("evidence must land in failures dir: %s", paths[0])
	}

	raw, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	var decoded domain.OutboxRecord
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("emitted JSON invalid: %v", err)
	}
	if decoded.Blocked.Evidences[0].Candidates[0].Confidence >= extract.AssigneeAutoThreshold {
		t.Fatal("persisted candidate should remain below auto threshold")
	}
}

func TestExplicitConfirmAllowsLowConfidenceAssignee(t *testing.T) {
	now, _ := fixedClock()
	p := New(testContacts(), t.TempDir())
	p.now = now

	sub, _, err := p.Ingest(VoiceRequest{
		AudioID: "a2", Speaker: domain.Speaker{ID: "spk2", Name: "小孙"},
		Range:  domain.AudioRange{StartMS: 100, EndMS: 4200},
		Accent: "sichuan", NoiseLevel: 0.9,
		PseudoText: "请 王 后天 完成 合同 盖章",
	})
	if err != nil {
		t.Fatal(err)
	}
	assignee := findItem(t, sub, domain.KindAssignee)

	if _, err := p.DecideItem(sub.ID, Decision{ItemID: assignee.ID, Confirm: true, Actor: "lead"}); err != nil {
		t.Fatalf("decide: %v", err)
	}

	record, err := p.Finalize(sub.ID, "lead")
	if err != nil {
		t.Fatal(err)
	}
	if record.Blocked != nil {
		t.Fatalf("explicit confirm should unblock: %+v", record.Blocked)
	}
	if record.Task == nil || record.Task.AssigneeID != "c-wang" {
		t.Fatalf("task should assign confirmed contact, got %+v", record.Task)
	}
	if record.Task.DueDate == "" {
		t.Fatal("deadline should be carried onto the task")
	}
}

func TestDuplicateVoicesMergeOnlyForSameMatterAndSpeaker(t *testing.T) {
	now, _ := fixedClock()
	p := New(testContacts(), t.TempDir())
	p.now = now

	req := func(audioID, speakerID string, start int64, text string) VoiceRequest {
		return VoiceRequest{
			AudioID: audioID, Speaker: domain.Speaker{ID: speakerID, Name: speakerID},
			Range:  domain.AudioRange{StartMS: start, EndMS: start + 1000},
			Accent: "mandarin", NoiseLevel: 0.1, PseudoText: text,
		}
	}

	first, merged, _ := p.Ingest(req("a1", "spk1", 0, "请 李 明天 完成 接口 联调"))
	if merged {
		t.Fatal("first message cannot be a merge")
	}
	// 同事项 + 同说话人：合并。
	second, merged, _ := p.Ingest(req("a2", "spk1", 2000, "请 李 明天 完成 接口 联调"))
	if !merged || second.ID != first.ID {
		t.Fatal("duplicate voice for same matter must merge into the same submission")
	}
	// 不同说话人：不合并。
	other, merged, _ := p.Ingest(req("a3", "spk2", 4000, "请 李 明天 完成 接口 联调"))
	if merged || other.ID == first.ID {
		t.Fatal("different speaker must produce a separate submission")
	}
	// 不同事项：不合并。
	another, merged, _ := p.Ingest(req("a4", "spk1", 6000, "请 张 下周 完成 机房 巡检"))
	if merged || another.ID == first.ID {
		t.Fatal("different matter must produce a separate submission")
	}

	// 第三条同事项留言使用新区间；再投一条完全重复区间验证去重。
	third, merged, _ := p.Ingest(req("a5", "spk1", 8000, "请 李 明天 完成 接口 联调"))
	if !merged || third.ID != first.ID {
		t.Fatal("third same-matter voice must merge")
	}
	dupRange, merged, _ := p.Ingest(req("a6", "spk1", 2000, "请 李 明天 完成 接口 联调"))
	if !merged {
		t.Fatal("duplicate range voice still merges by matter+speaker")
	}
	if len(dupRange.AudioRanges) != 3 {
		t.Fatalf("expected 3 unique ranges after dedup, got %d: %+v", len(dupRange.AudioRanges), dupRange.AudioRanges)
	}

	record, err := p.Finalize(first.ID, "lead")
	if err != nil {
		t.Fatal(err)
	}
	if len(record.TranscriptVersions) != 4 {
		t.Fatalf("expected 4 transcript versions, got %d", len(record.TranscriptVersions))
	}
	if len(record.Revisions) == 0 {
		t.Fatal("merge revisions must be recorded")
	}
	if len(record.AudioRanges) != 3 {
		t.Fatalf("emitted audio ranges must be deduped: %+v", record.AudioRanges)
	}
}

func TestOriginalWordsSpeakerAndUncertaintyArePreserved(t *testing.T) {
	now, _ := fixedClock()
	p := New(testContacts(), t.TempDir())
	p.now = now

	sub, _, err := p.Ingest(VoiceRequest{
		AudioID: "a6", Speaker: domain.Speaker{ID: "spk9", Name: "老周"},
		Range:  domain.AudioRange{StartMS: 0, EndMS: 3000},
		Accent: "hunan", NoiseLevel: 0.8,
		PseudoText: "请 王 月底 前 完成 预算 复盘",
	})
	if err != nil {
		t.Fatal(err)
	}

	tv := sub.TranscriptVersions[0]
	if tv.Text == "" || tv.Accent != "hunan" || tv.SNRDB == 0 {
		t.Fatalf("mock acoustic evidence missing: %+v", tv)
	}
	if len(tv.Uncertain) == 0 {
		t.Fatal("low-confidence tokens must retain uncertainty info")
	}
	if sub.Utterances[0].Speaker.ID != "spk9" || sub.Utterances[0].Text != tv.Text {
		t.Fatal("verbatim utterance and speaker must be preserved")
	}
}
