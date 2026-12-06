// Package transcribe 提供本地 mock 语音转写：不访问外部服务，
// 通过注入口音与环境噪声生成带不确定性标注的转写结果。
package transcribe

import (
	"hash/fnv"
	"math"
	"strings"
	"time"

	"voicetask/internal/domain"
)

const TranscriberName = "local-mock-v1"

// 低置信阈值：低于该值的 token 必须带备选词。
const LowConfidenceCutoff = 0.75

// AudioInput 是一段待转写语音的描述。PseudoText 为 mock 识别出的
// 原始词序列（空格分隔），真实部署时由 ASR 模型产生。
type AudioInput struct {
	AudioID    string
	Speaker    domain.Speaker
	Range      domain.AudioRange
	Language   string
	Accent     string
	NoiseLevel float64 // 0..1
	PseudoText string
}

// 常见近音/口音混淆词表，用于生成备选词。
var confusable = map[string][]string{
	"王":    {"汪", "黄"},
	"汪":    {"王", "黄"},
	"黄":    {"王", "汪"},
	"李":    {"黎", "吕"},
	"黎":    {"李", "吕"},
	"张":    {"章", "姜"},
	"章":    {"张", "姜"},
	"陈":    {"程", "岑"},
	"程":    {"陈", "岑"},
	"刘":    {"柳", "牛"},
	"周":    {"邹", "朱"},
	"wang": {"wong", "huang"},
	"li":   {"lee", "lü"},
}

var accentPenalty = map[string]float64{
	"mandarin":  0,
	"sichuan":   0.35,
	"hunan":     0.45,
	"cantonese": 0.5,
	"shanghai":  0.3,
}

// Mock 是确定性的本地转写器：相同输入永远得到相同输出，便于测试与留痕。
type Mock struct{}

func New() *Mock { return &Mock{} }

func (m *Mock) Transcribe(in AudioInput, version int, now time.Time) domain.TranscriptVersion {
	noise := clamp01(in.NoiseLevel)
	penalty := accentPenalty[strings.ToLower(in.Accent)]
	base := 0.97 - noise*0.28 - penalty*0.18

	tokens := strings.Fields(in.PseudoText)
	uncertain := make([]domain.UncertainToken, 0, len(tokens))
	sum := 0.0
	for idx, token := range tokens {
		jitter := deterministicJitter(in.AudioID, idx)
		conf := clamp01(base + jitter)
		sum += conf
		if conf < LowConfidenceCutoff {
			alts := confusable[token]
			if len(alts) == 0 {
				// 未知词也保留一个显式备选标记，避免静默当成确定结果。
				alts = []string{"?"}
			}
			uncertain = append(uncertain, domain.UncertainToken{
				Text:         token,
				Confidence:   round2(conf),
				Alternatives: alts,
			})
		}
	}

	overall := 0.0
	if len(tokens) > 0 {
		overall = round2(sum / float64(len(tokens)))
	}

	return domain.TranscriptVersion{
		Version:     version,
		Text:        strings.Join(tokens, " "),
		Language:    defaultString(in.Language, "zh-CN"),
		Confidence:  overall,
		Uncertain:   uncertain,
		CreatedAt:   now,
		Transcriber: TranscriberName,
		Accent:      in.Accent,
		NoiseLevel:  round2(noise),
		SNRDB:       round2(42 * (1 - noise)),
	}
}

func deterministicJitter(seed string, idx int) float64 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(seed))
	_, _ = h.Write([]byte{byte(idx + 1)})
	// 映射到 [-0.06, 0.04)，噪声词普遍略偏低。
	v := float64(h.Sum32()%1000) / 1000.0
	return v*0.1 - 0.06
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func defaultString(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
