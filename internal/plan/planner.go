package plan

import (
	"fmt"
	"hash/fnv"
	"strings"

	"nlqsql/internal/model"
)

// Planner produces multiple candidate execution plans locally, without any
// database connection. Costs are deterministic functions of the SQL shape so
// the same input always yields the same estimate.
type Planner struct{}

func New() Planner { return Planner{} }

const baseTableRows = 1_200_000

type strategy struct {
	id       string
	name     string
	indexes  []string
	fullScan bool
	filter   float64 // selectivity multiplier
	shuffle  float64 // shuffle/aggregation penalty
	note     string
}

// Plan builds three candidates and marks the cheapest as selected.
func (p Planner) Plan(c *model.Catalog, in *model.Intent, sql string) []model.Plan {
	_ = p
	t := c.Table(in.Table)
	timeIndexed := t != nil && t.TimeCol != ""

	strategies := []strategy{
		{
			id: "plan_index_range", name: "索引范围扫描 + 本地聚合",
			indexes:  indexList(timeIndexed, in.Dimensions),
			fullScan: false,
			filter:   selectivity(in),
			shuffle:  1.0,
			note:     "走时间与维度索引，回表后流式聚合",
		},
		{
			id: "plan_full_scan", name: "全表扫描 + 哈希聚合",
			indexes:  nil,
			fullScan: true,
			filter:   1.0,
			shuffle:  1.35,
			note:     "无索引依赖，适合小集群兜底",
		},
		{
			id: "plan_materialized", name: "预聚合物化视图改写",
			indexes:  []string{"mv_daily_region_channel"},
			fullScan: false,
			filter:   selectivity(in) * 0.18,
			shuffle:  0.4,
			note:     "命中日粒度物化视图，扫描量最低但存在新鲜度延迟",
		},
	}

	plans := make([]model.Plan, 0, len(strategies))
	for i, st := range strategies {
		rows := float64(baseTableRows) * st.filter
		io := rows * 0.12
		cpu := rows * 0.03 * st.shuffle
		if st.fullScan {
			io = float64(baseTableRows) * 0.18
		}
		total := io + cpu
		plans = append(plans, model.Plan{
			ID:        st.id,
			Strategy:  st.name,
			SQL:       decorateSQL(sql, st, i),
			UsesIndex: st.indexes,
			FullScan:  st.fullScan,
			Cost: model.Cost{
				Strategy: st.name,
				Rows:     round2(rows),
				IO:       round2(io),
				CPU:      round2(cpu),
				Total:    round2(total),
				Formula: fmt.Sprintf(
					"rows=%d*%.2f; io=rows*%.2f; cpu=rows*0.03*%.2f; total=io+cpu",
					baseTableRows, st.filter, ioFactor(st), st.shuffle),
			},
		})
	}

	best := 0
	for i := 1; i < len(plans); i++ {
		if plans[i].Cost.Total < plans[best].Cost.Total {
			best = i
		}
	}
	// Keep input order stable; caller reads SelectedPlanId separately.
	_ = best
	return plans
}

// Cheapest returns the plan id with the lowest total cost.
func Cheapest(plans []model.Plan) string {
	best := plans[0].ID
	bestCost := plans[0].Cost.Total
	for _, p := range plans[1:] {
		if p.Cost.Total < bestCost {
			bestCost = p.Cost.Total
			best = p.ID
		}
	}
	return best
}

func indexList(timeIndexed bool, dims []string) []string {
	var idx []string
	if timeIndexed {
		idx = append(idx, "idx_order_date")
	}
	if len(dims) > 0 {
		idx = append(idx, "idx_region_channel")
	}
	return idx
}

func selectivity(in *model.Intent) float64 {
	s := 1.0
	if in.TimeRange != nil && in.TimeRange.Start != "" {
		// Deterministic window selectivity keyed off the window text.
		h := fnv.New32a()
		h.Write([]byte(in.TimeRange.Raw))
		s = 0.25 + float64(h.Sum32()%40)/100.0 // 0.25 .. 0.64
	}
	s *= 1.0 - 0.12*float64(len(in.Filters))
	if s < 0.05 {
		s = 0.05
	}
	return round2(s)
}

func ioFactor(st strategy) float64 {
	if st.fullScan {
		return 0.18
	}
	return 0.12
}

func decorateSQL(sql string, st strategy, ordinal int) string {
	hint := ""
	switch {
	case strings.Contains(st.id, "index"):
		hint = "-- plan: index range scan\n"
	case strings.Contains(st.id, "full"):
		hint = "-- plan: full table scan\n"
	default:
		hint = "-- plan: materialized view rewrite\n"
	}
	_ = ordinal
	return hint + sql
}

func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}
