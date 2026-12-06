package extract

import (
	"regexp"
	"strings"
	"time"
)

// 不确定语气词：出现即降低截止时间置信度。
var hedgeWords = []string{"大概", "可能", "好像", "似乎", "应该", "也许"}

var (
	dayAfterPattern = regexp.MustCompile(`(大后天|后天|明天|今天)`)
	weekdayPattern  = regexp.MustCompile(`((?:下|这)?(?:周|星期)[一二三四五六日天])`)
	monthDayPattern = regexp.MustCompile(`(\d{1,2})\s*月\s*(\d{1,2})\s*[日号]`)
	monthEndPattern = regexp.MustCompile(`(下?个?月底)`)
)

var weekdayIndex = map[string]int{
	"一": 1, "二": 2, "三": 3, "四": 4, "五": 5, "六": 6, "日": 0, "天": 0,
}

var dayOffset = map[string]int{
	"今天": 0, "明天": 1, "后天": 2, "大后天": 3,
}

type deadlineHit struct {
	raw        string
	date       time.Time
	confidence float64
}

// parseDeadline 从文本中提取一个最具体的截止时间；无命中返回 nil。
func parseDeadline(text string, ref time.Time, uncertainTexts map[string]float64) *deadlineHit {
	hedged := containsAny(text, hedgeWords)

	var hit *deadlineHit
	if m := monthDayPattern.FindStringSubmatch(text); m != nil {
		year := ref.Year()
		d := time.Date(year, time.Month(atoi(m[1])), atoi(m[2]), 18, 0, 0, 0, ref.Location())
		if d.Before(ref) {
			d = d.AddDate(1, 0, 0)
		}
		hit = &deadlineHit{raw: m[0], date: d, confidence: 0.9}
	} else if m := monthEndPattern.FindStringSubmatch(text); m != nil {
		monthEnd := time.Date(ref.Year(), ref.Month()+1, 0, 18, 0, 0, 0, ref.Location())
		if strings.Contains(m[1], "下") {
			monthEnd = time.Date(ref.Year(), ref.Month()+2, 0, 18, 0, 0, 0, ref.Location())
		}
		hit = &deadlineHit{raw: m[0], date: monthEnd, confidence: 0.82}
	} else if m := weekdayPattern.FindStringSubmatch(text); m != nil {
		hit = &deadlineHit{raw: m[1], date: nextWeekday(ref, m[1]), confidence: 0.85}
	} else if m := dayAfterPattern.FindStringSubmatch(text); m != nil {
		hit = &deadlineHit{
			raw:        m[1],
			date:       ref.AddDate(0, 0, dayOffset[m[1]]),
			confidence: 0.92,
		}
	}

	if hit == nil {
		return nil
	}
	hit.date = time.Date(hit.date.Year(), hit.date.Month(), hit.date.Day(), 18, 0, 0, 0, ref.Location())

	if hedged {
		hit.confidence *= 0.85
	}
	if _, ok := uncertainTexts[hit.raw]; ok {
		// 显式相对日期语义明确：词级噪声只作为旁证，设置下限；
		// 真正的"大概/可能"等不确定语气已在上面降权。
		hit.confidence = maxFloat(hit.confidence, 0.82)
	}
	hit.confidence = round2(hit.confidence)
	return hit
}

func maxFloat(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func nextWeekday(ref time.Time, phrase string) time.Time {
	target := 0
	for ch, idx := range weekdayIndex {
		if strings.Contains(phrase, ch) {
			target = idx
			break
		}
	}
	delta := (target - int(ref.Weekday()) + 7) % 7
	if strings.HasPrefix(phrase, "下") || delta == 0 {
		if delta == 0 {
			delta = 7
		}
		if strings.HasPrefix(phrase, "下") && delta < 7 {
			delta += 7
		}
	}
	return ref.AddDate(0, 0, delta)
}

func containsAny(text string, words []string) bool {
	for _, w := range words {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

func minFloat(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}
