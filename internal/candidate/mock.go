// Package candidate 提供本地 mock 的候选说话人生成。
//
// mock 综合三类证据生成候选：声纹相似度、时间重叠/邻接、人工归属。
// 它只产出带来源、分数与处理状态(pending)的候选，绝不替用户决定，
// 低置信结果会被明确标注，由上层保持未归属。
package candidate

import (
	"math"
	"time"

	"speakerdesk/domain"
	"speakerdesk/internal/idgen"
)

// voiceprintFloor 低于该相似度的声纹候选直接丢弃（噪声）。
const voiceprintFloor = 0.35

// Mock 是确定性的本地候选提供者。
type Mock struct {
	// embeddings 为说话人声纹的 mock 向量。
	embeddings map[string][]float64
	// segmentVoice 是句子 ID 到“真实”声纹向量的映射，模拟 ASR 声纹轨道。
	segmentVoice map[string][]float64
	// manualHints 是句子 ID 到人工归属说话人 ID 的映射。
	manualHints map[string]string
	now         func() time.Time
}

func New(now func() time.Time) *Mock {
	if now == nil {
		now = time.Now
	}
	return &Mock{
		embeddings:   map[string][]float64{},
		segmentVoice: map[string][]float64{},
		manualHints:  map[string]string{},
		now:          now,
	}
}

// RegisterVoice 注册说话人声纹与某句的声纹轨道。
func (m *Mock) RegisterVoice(speakerID string, embedding []float64) {
	m.embeddings[speakerID] = embedding
}

// BindSegmentVoice 绑定句子到一条声纹向量（模拟音频轨）。
func (m *Mock) BindSegmentVoice(utteranceID string, embedding []float64) {
	m.segmentVoice[utteranceID] = embedding
}

// AddManualHint 录入一条人工归属线索，候选来源标为 manual。
func (m *Mock) AddManualHint(utteranceID, speakerID string) {
	m.manualHints[utteranceID] = speakerID
}

// Result 是一次候选生成的结果。
type Result struct {
	Candidates    []domain.Candidate
	Sources       []domain.CandidateSource
	LowConfidence bool
}

// Generate 为单句生成候选。utterances 用于计算时间重叠/邻接证据。
func (m *Mock) Generate(u domain.Utterance, speakers []domain.Speaker, utterances []domain.Utterance) Result {
	now := m.now()
	res := Result{}
	add := func(spID string, src domain.CandidateSource, score float64, evidence string) {
		conf := clamp(score)
		c := domain.Candidate{
			ID:          idgen.New("cand"),
			UtteranceID: u.ID,
			SpeakerID:   spID,
			Source:      src,
			Score:       score,
			Confidence:  conf,
			Evidence:    evidence,
			Status:      domain.CandPending,
			CreatedAt:   now,
		}
		res.Candidates = append(res.Candidates, c)
		res.Sources = appendUnique(res.Sources, src)
		if conf < domain.LowConfidenceThreshold {
			res.LowConfidence = true
		}
	}

	// 1) 声纹：与注册向量做余弦相似度。
	if voice, ok := m.segmentVoice[u.ID]; ok {
		for _, sp := range speakers {
			ref, ok := m.embeddings[sp.ID]
			if !ok {
				continue
			}
			score := cosine(voice, ref)
			if score < voiceprintFloor {
				continue
			}
			add(sp.ID, domain.SourceVoiceprint, score, "voiceprint cosine similarity")
		}
	}

	// 2) 时间重叠/邻接：与已归属句子时间相交则继承其说话人。
	for _, other := range utterances {
		if other.ID == u.ID || other.Anchor.Status != domain.AnchorAssigned {
			continue
		}
		switch overlapKind(u, other) {
		case "overlap":
			add(other.Anchor.SpeakerID, domain.SourceOverlap, 0.68, "time overlap with assigned utterance")
		case "adjacent":
			add(other.Anchor.SpeakerID, domain.SourceOverlap, 0.72, "adjacent to assigned utterance")
		}
	}

	// 3) 人工归属线索：最高置信，但仍是待确认候选。
	if spID, ok := m.manualHints[u.ID]; ok {
		add(spID, domain.SourceManual, 0.95, "manual attribution hint")
	}

	return res
}

// overlapKind 返回两句的时间关系：overlap（相交）、adjacent（间隙 <=1s）或空串。
func overlapKind(a, b domain.Utterance) string {
	if a.StartMs < b.EndMs && b.StartMs < a.EndMs {
		return "overlap"
	}
	gap := int64(1000)
	if a.StartMs >= b.EndMs && a.StartMs-b.EndMs <= gap {
		return "adjacent"
	}
	if b.StartMs >= a.EndMs && b.StartMs-a.EndMs <= gap {
		return "adjacent"
	}
	return ""
}

func cosine(a, b []float64) float64 {
	if len(a) != len(b) || len(a) == 0 {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		dot += a[i] * b[i]
		na += a[i] * a[i]
		nb += b[i] * b[i]
	}
	if na == 0 || nb == 0 {
		return 0
	}
	return dot / (math.Sqrt(na) * math.Sqrt(nb))
}

func clamp(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func appendUnique(xs []domain.CandidateSource, x domain.CandidateSource) []domain.CandidateSource {
	for _, v := range xs {
		if v == x {
			return xs
		}
	}
	return append(xs, x)
}
