package nlp

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"nlqsql/internal/model"
)

// parseTime resolves common Chinese time windows and the grouping grain.
// Bounds are materialized as literal dates so the generated SQL is fully
// self-contained and editable.
func parseTime(q string) (*model.TimeRange, string) {
	now := time.Now().UTC()
	grain := model.GrainTotal

	switch {
	case strings.Contains(q, "按小时") || strings.Contains(q, "每小时"):
		grain = model.GrainHour
	case strings.Contains(q, "按月") || strings.Contains(q, "每月"):
		grain = model.GrainMonth
	case strings.Contains(q, "按天") || strings.Contains(q, "每日") || strings.Contains(q, "每天"):
		grain = model.GrainDay
	}

	switch {
	case strings.Contains(q, "本月") || strings.Contains(q, "这个月"):
		start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, 0).Add(-time.Second)
		return rangeTR("本月", start, end), windowFloor(grain, model.GrainDay)
	case strings.Contains(q, "上月") || strings.Contains(q, "上个月"):
		start := time.Date(now.Year(), now.Month()-1, 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, 1, 0).Add(-time.Second)
		return rangeTR("上月", start, end), windowFloor(grain, model.GrainDay)
	case strings.Contains(q, "昨天"):
		day := now.AddDate(0, 0, -1)
		start := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
		end := start.Add(24*time.Hour - time.Second)
		return rangeTR("昨天", start, end), windowFloor(grain, model.GrainDay)
	}

	if n, ok := trailingDays(q); ok {
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC).
			AddDate(0, 0, -(n - 1))
		end := time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, time.UTC)
		raw := fmt.Sprintf("近%d天", n)
		return rangeTR(raw, start, end), windowFloor(grain, model.GrainDay)
	}

	if grain != model.GrainTotal {
		return &model.TimeRange{Raw: "未限定时间窗口"}, grain
	}
	return nil, grain
}

func trailingDays(q string) (int, bool) {
	markers := []string{"近", "最近"}
	for _, m := range markers {
		idx := strings.Index(q, m)
		if idx < 0 {
			continue
		}
		rest := q[idx+len(m):]
		num := strings.Builder{}
		for _, r := range rest {
			if r >= '0' && r <= '9' {
				num.WriteRune(r)
				continue
			}
			break
		}
		if num.Len() == 0 {
			continue
		}
		n, err := strconv.Atoi(num.String())
		if err != nil || n <= 0 {
			continue
		}
		if strings.Contains(rest, "天") || strings.Contains(rest, "日") {
			return n, true
		}
	}
	return 0, false
}

func rangeTR(raw string, start, end time.Time) *model.TimeRange {
	s := start.Format("2006-01-02")
	e := end.Format("2006-01-02")
	return &model.TimeRange{
		Raw:   raw,
		Start: s,
		End:   e,
		Expr:  "",
	}
}

// windowFloor defaults to the window's natural grain but preserves an
// explicitly requested coarser/finer grouping (e.g. 本月 + 按月 -> month).
func windowFloor(explicit, fallback string) string {
	if explicit != model.GrainTotal {
		return explicit
	}
	return fallback
}
