// Package pipeline 串联 mock 转写、信息提取、分步确认与 JSON 投递，
// 并负责同事项合并与三类数据的去重。
package pipeline

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"voicetask/internal/domain"
	"voicetask/internal/extract"
	"voicetask/internal/transcribe"
)

// VoiceRequest 是一段新语音留言的输入。
type VoiceRequest struct {
	AudioID    string            `json:"audio_id"`
	Speaker    domain.Speaker    `json:"speaker"`
	Range      domain.AudioRange `json:"range"`
	Language   string            `json:"language,omitempty"`
	Accent     string            `json:"accent"`
	NoiseLevel float64           `json:"noise_level"`
	PseudoText string            `json:"pseudo_text"`
	MatterKey  string            `json:"matter_key,omitempty"` // 可空：为空时由文本推导
}

type Pipeline struct {
	mu          sync.Mutex
	mock        *transcribe.Mock
	extractor   *extract.Service
	outDir      string
	now         func() time.Time
	submissions map[string]*domain.Submission
}

func New(contacts []domain.Contact, outDir string) *Pipeline {
	return &Pipeline{
		mock:        transcribe.New(),
		extractor:   extract.New(contacts),
		outDir:      outDir,
		now:         time.Now,
		submissions: make(map[string]*domain.Submission),
	}
}

// Ingest 处理一段语音：保留原话/说话人/不确定性，并提取候选项。
// 同一说话人、同一事项的重复语音只做合并，不新建提交。
func (p *Pipeline) Ingest(req VoiceRequest) (*domain.Submission, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	now := p.now()
	version := domain.TranscriptVersion{}
	merged := false

	matterKey := strings.TrimSpace(req.MatterKey)
	if matterKey == "" {
		matterKey = deriveMatterKey(req.PseudoText)
	}

	existing := p.findSubmission(matterKey, req.Speaker.ID)
	if existing != nil {
		merged = true
		version = p.mock.Transcribe(transcribe.AudioInput{
			AudioID: req.AudioID, Speaker: req.Speaker, Range: req.Range,
			Language: req.Language, Accent: req.Accent,
			NoiseLevel: req.NoiseLevel, PseudoText: req.PseudoText,
		}, len(existing.TranscriptVersions)+1, now)

		existing.AudioRanges = dedupAudioRanges(append(existing.AudioRanges, req.Range))
		existing.TranscriptVersions = append(existing.TranscriptVersions, version)
		existing.Utterances = append(existing.Utterances, domain.Utterance{
			Speaker: req.Speaker, Range: req.Range, Text: version.Text, Confidence: version.Confidence,
		})
		existing.Revisions = append(existing.Revisions, domain.Revision{
			At: now, Actor: "system", Field: "merge",
			OldValue: "", NewValue: req.AudioID,
			Reason: "duplicate-voice-same-matter",
		})
		p.appendExtracted(existing, req, version, now)
		existing.UpdatedAt = now
		return existing, merged, nil
	}

	version = p.mock.Transcribe(transcribe.AudioInput{
		AudioID: req.AudioID, Speaker: req.Speaker, Range: req.Range,
		Language: req.Language, Accent: req.Accent,
		NoiseLevel: req.NoiseLevel, PseudoText: req.PseudoText,
	}, 1, now)

	sub := &domain.Submission{
		ID:                 fmt.Sprintf("sub-%s-%d", matterKey, now.UnixNano()),
		MatterKey:          matterKey,
		Status:             domain.SubmissionOpen,
		Speaker:            req.Speaker,
		AudioRanges:        []domain.AudioRange{req.Range},
		TranscriptVersions: []domain.TranscriptVersion{version},
		Utterances: []domain.Utterance{{
			Speaker: req.Speaker, Range: req.Range, Text: version.Text, Confidence: version.Confidence,
		}},
		CreatedAt: now,
		UpdatedAt: now,
	}
	p.appendExtracted(sub, req, version, now)
	p.submissions[sub.ID] = sub
	return sub, merged, nil
}

func (p *Pipeline) appendExtracted(sub *domain.Submission, req VoiceRequest, tv domain.TranscriptVersion, now time.Time) {
	ut := domain.Utterance{Speaker: req.Speaker, Range: req.Range, Text: tv.Text, Confidence: tv.Confidence}
	items := p.extractor.Extract(ut, tv.Uncertain, now)
	for _, item := range items {
		if !hasItem(sub.Items, item.ID, item.Kind) {
			sub.Items = append(sub.Items, item)
		}
	}
}

func (p *Pipeline) findSubmission(matterKey, speakerID string) *domain.Submission {
	keys := make([]string, 0, len(p.submissions))
	for k := range p.submissions {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		sub := p.submissions[k]
		if sub.Status == domain.SubmissionOpen && sub.MatterKey == matterKey && sub.Speaker.ID == speakerID {
			return sub
		}
	}
	return nil
}

func hasItem(items []*domain.ExtractedItem, id string, kind domain.ItemKind) bool {
	for _, it := range items {
		if it.ID == id && it.Kind == kind {
			return true
		}
	}
	return false
}

// deriveMatterKey 从原话中提取稳定的事项键：取前 8 个有效字符，
// 使重复留言（即使时间不同）也能归并到同一事项。
func deriveMatterKey(text string) string {
	cleaned := strings.NewReplacer(" ", "", "，", "", "。", "", ",", "", ".", "").Replace(text)
	runes := []rune(cleaned)
	if len(runes) > 8 {
		runes = runes[:8]
	}
	if len(runes) == 0 {
		return "matter-unknown"
	}
	return "matter-" + string(runes)
}

func (p *Pipeline) GetSubmission(id string) (*domain.Submission, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	sub, ok := p.submissions[id]
	if !ok {
		return nil, os.ErrNotExist
	}
	return sub, nil
}

// Contacts 返回联系人目录快照。
func (p *Pipeline) Contacts() []domain.Contact {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]domain.Contact, len(p.extractor.Contacts()))
	copy(out, p.extractor.Contacts())
	return out
}

// AddContact 增补联系人（提取器内部去重）。
func (p *Pipeline) AddContact(c domain.Contact) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.extractor.AddContact(c)
}

func (p *Pipeline) OutDir() string { return p.outDir }

// ensureOutDir 惰性创建投递目录。
func (p *Pipeline) ensureOutDir() error {
	return os.MkdirAll(p.outDir, 0o755)
}
