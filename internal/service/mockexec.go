package service

import (
	"fmt"
	"hash/fnv"
	"strings"

	"nlqsql/internal/model"
)

// mockExec fabricates deterministic result rows without a database. Values
// are derived from field names and plan id so re-runs are reproducible and
// different plans can be compared against the same snapshot shape.
func mockExec(q *model.Query, p *model.Plan) ([]map[string]any, int64) {
	c := q.Intent
	periods := periodValues(c.Grain, c.TimeRange)
	filterKeys := append([]string(nil), c.Filters...)

	rows := make([]map[string]any, 0, len(periods)*max1(len(c.Dimensions)))
	for _, period := range periods {
		base := rowSeed(q.ID, p.ID, period)
		row := map[string]any{}
		if period != "" {
			row["stat_period"] = period
		}
		for _, dim := range c.Dimensions {
			row[dim] = dimValue(dim, filterKeys, base)
		}
		for _, measure := range c.Measures {
			row[measure] = measureValue(measure, base)
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		row := map[string]any{}
		base := rowSeed(q.ID, p.ID, "total")
		for _, measure := range c.Measures {
			row[measure] = measureValue(measure, base)
		}
		rows = append(rows, row)
	}
	return rows, int64(3 + (rowSeed(q.ID, p.ID, "latency") % 17))
}

func periodValues(grain string, tr *model.TimeRange) []string {
	if grain == model.GrainTotal {
		return []string{""}
	}
	n := 3
	if tr != nil && tr.Raw != "" {
		switch {
		case contains(tr.Raw, "7"):
			n = 7
		case contains(tr.Raw, "30"), contains(tr.Raw, "月"):
			n = 5
		case contains(tr.Raw, "3"):
			n = 3
		}
	}
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		switch grain {
		case model.GrainHour:
			out = append(out, fmt.Sprintf("2026-12-07 %02d:00:00", 8+i))
		case model.GrainMonth:
			out = append(out, fmt.Sprintf("2026-%02d", 12-n+i+1))
		default:
			out = append(out, fmt.Sprintf("2026-12-%02d", 1+i))
		}
	}
	return out
}

func rowSeed(parts ...string) uint32 {
	h := fnv.New32a()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte("|"))
	}
	return h.Sum32()
}

func dimValue(name string, filters []string, seed uint32) string {
	for _, f := range filters {
		col, val, ok := cut(f, "=")
		if ok && col == name {
			return val
		}
	}
	options := map[string][]string{
		"region":  {"华东", "华南", "华北"},
		"channel": {"线上", "线下"},
	}
	if vals, ok := options[name]; ok {
		return vals[int(seed)%len(vals)]
	}
	return fmt.Sprintf("%s_%d", name, seed%100)
}

func measureValue(name string, seed uint32) float64 {
	base := float64(1000+(seed%9000)) / 1.0
	switch name {
	case "order_count":
		return float64(50 + seed%400)
	case "gmv":
		return float64(int(base * 12.5))
	case "gross_profit":
		return float64(int(base * 3.2))
	case "cost_amount":
		return float64(int(base * 8.1))
	default:
		return float64(int(base))
	}
}

func max1(n int) int {
	if n <= 0 {
		return 1
	}
	return n
}

func contains(s, sub string) bool {
	return strings.Contains(s, sub)
}

func cut(s, sep string) (string, string, bool) {
	return strings.Cut(s, sep)
}
