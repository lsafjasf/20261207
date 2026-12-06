package recognize

import (
	"math"
	"sort"
	"strings"

	"notescribe/internal/model"
)

// Lexicon 定义符号/缩写的候选字典：潦草笔迹可能映射到多个词条。
var Lexicon = map[string][]model.Candidate{
	"w/": {
		{Value: "with", Confidence: 0.62, Source: "abbreviation-dict"},
		{Value: "w", Confidence: 0.21, Source: "shape-match"},
	},
	"w/o": {
		{Value: "without", Confidence: 0.66, Source: "abbreviation-dict"},
		{Value: "w", Confidence: 0.18, Source: "shape-match"},
	},
	"&": {
		{Value: "and", Confidence: 0.7, Source: "symbol-dict"},
		{Value: "et", Confidence: 0.15, Source: "shape-match"},
	},
	"mtg": {
		{Value: "meeting", Confidence: 0.71, Source: "abbreviation-dict"},
		{Value: "mtg", Confidence: 0.19, Source: "shape-match"},
	},
	"rec": {
		{Value: "record", Confidence: 0.55, Source: "abbreviation-dict"},
		{Value: "recognize", Confidence: 0.3, Source: "context-lm"},
		{Value: "rec", Confidence: 0.12, Source: "shape-match"},
	},
	"q4": {
		{Value: "q4", Confidence: 0.58, Source: "shape-match"},
		{Value: "quarter 4", Confidence: 0.34, Source: "context-lm"},
	},
	"~": {
		{Value: "approximately", Confidence: 0.64, Source: "symbol-dict"},
		{Value: "about", Confidence: 0.24, Source: "context-lm"},
	},
	"->": {
		{Value: "leads to", Confidence: 0.6, Source: "symbol-dict"},
		{Value: "then", Confidence: 0.26, Source: "context-lm"},
	},
	"rec2": {
		{Value: "reconcile", Confidence: 0.48, Source: "abbreviation-dict"},
		{Value: "recognize", Confidence: 0.32, Source: "context-lm"},
	},
}

// domainBigrams 是领域上下文里高频相邻词，命中的候选会被加权。
var domainBigrams = map[string]float64{
	"meeting record":     0.22,
	"record q4":          0.18,
	"q4 revenue":         0.2,
	"without approval":   0.2,
	"with team":          0.16,
	"approximately 30":   0.24,
	"recognize symbols":  0.2,
	"reconcile accounts": 0.23,
}

// neighborWindow 取已确认上下文词，用于 bigram 加分。
func neighborWindow(confirmed []string, index int) (prev, next string) {
	if index > 0 && index-1 < len(confirmed) {
		prev = strings.ToLower(confirmed[index-1])
	}
	if index < len(confirmed) {
		next = strings.ToLower(confirmed[index])
	}
	return prev, next
}

// RankCandidates 结合已确认的上下文词条对候选重新打分并排序。
func RankCandidates(token string, base []model.Candidate, confirmed []string, index int) []model.Candidate {
	prev, next := neighborWindow(confirmed, index)
	out := make([]model.Candidate, len(base))
	copy(out, base)
	for i := range out {
		value := strings.ToLower(out[i].Value)
		bonus := 0.0
		if prev != "" {
			bonus += domainBigrams[prev+" "+value]
		}
		if next != "" {
			bonus += domainBigrams[value+" "+next]
		}
		if prev == "" && next == "" {
			bonus += 0.03
		}
		out[i].Confidence = roundScore(math.Min(0.99, out[i].Confidence+bonus))
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Confidence > out[j].Confidence
	})
	return out
}

func roundScore(v float64) float64 {
	return math.Round(v*100) / 100
}
