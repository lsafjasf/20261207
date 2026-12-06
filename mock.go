package main

import (
	"fmt"
	"hash/fnv"
	"strings"
)

// mergeThreshold 以下的置信度只生成候选，需人工确认后才合并。
const mergeThreshold = 0.8

// Synonym 是 mock 返回的多语言同义表达。
type Synonym struct {
	Lang        string  `json:"lang"`
	Text        string  `json:"text"`
	SemanticKey string  `json:"semanticKey"`
	Confidence  float64 `json:"confidence"`
}

// supportedLangs 是 mock 覆盖的目标语言。
var supportedLangs = []string{"zh", "en", "fr", "ja"}

// lexicon 是本地 mock 的多语言同义表达表，按语义键组织。
var lexicon = map[string]map[string]string{
	"pref:like:coffee": {
		"zh": "我喜欢咖啡",
		"en": "I like coffee",
		"fr": "J'aime le café",
		"ja": "私はコーヒーが好きです",
	},
	"pref:like:tea": {
		"zh": "我喜欢茶",
		"en": "I like tea",
		"fr": "J'aime le thé",
		"ja": "私はお茶が好きです",
	},
	"pref:dislike:coffee": {
		"zh": "我不喜欢咖啡",
		"en": "I don't like coffee",
		"fr": "Je n'aime pas le café",
		"ja": "私はコーヒーが嫌いです",
	},
}

// normalize 用于在词表中查找原句。
func normalize(text string) string {
	return strings.ToLower(strings.TrimSpace(text))
}

// semanticKeyOf 返回文本对应的语义键；未知文本回退到文本自身归一化结果。
func semanticKeyOf(text string) string {
	norm := normalize(text)
	for key, byLang := range lexicon {
		for _, phrase := range byLang {
			if normalize(phrase) == norm {
				return key
			}
		}
	}
	return "raw:" + norm
}

// mockSynonyms 从本地 mock 取得多语言同义表达。
// 词表命中时置信度高（直接合并）；未命中时按哈希给出低置信候选。
func mockSynonyms(text, sourceLang string) []Synonym {
	key := semanticKeyOf(text)
	var out []Synonym
	if byLang, ok := lexicon[key]; ok {
		for _, lang := range supportedLangs {
			if lang == sourceLang {
				continue
			}
			phrase, ok := byLang[lang]
			if !ok {
				continue
			}
			out = append(out, Synonym{
				Lang:        lang,
				Text:        phrase,
				SemanticKey: key,
				Confidence:  0.95,
			})
		}
		return out
	}
	// 未知表达：mock 只能给出低置信的伪翻译，必须人工确认。
	for _, lang := range supportedLangs {
		if lang == sourceLang {
			continue
		}
		out = append(out, Synonym{
			Lang:        lang,
			Text:        fmt.Sprintf("[%s] %s", lang, text),
			SemanticKey: key,
			Confidence:  lowConfidence(text, lang),
		})
	}
	return out
}

// lowConfidence 生成确定性的低置信度（0.30–0.69），保证低于合并阈值。
func lowConfidence(text, lang string) float64 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(text + "|" + lang))
	return 0.30 + float64(h.Sum32()%40)/100.0
}
