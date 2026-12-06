package nlp

import (
	"testing"

	"nlqsql/internal/catalog"
	"nlqsql/internal/model"
)

func TestParseResolvesMeasuresDimensionsAndGrain(t *testing.T) {
	p := New(catalog.Fixture())
	in := p.Parse("近7天华东区域每天的销售额和订单量")

	if in.Table != "dwd_sales_order_d" {
		t.Fatalf("table = %q", in.Table)
	}
	if in.Grain != model.GrainDay {
		t.Fatalf("grain = %q, want day", in.Grain)
	}
	if in.TimeRange == nil || in.TimeRange.Start == "" {
		t.Fatal("time range not resolved")
	}
	assertContains(t, in.Measures, "gmv")
	assertContains(t, in.Measures, "order_count")
	assertContains(t, in.Dimensions, "region")
	if len(in.Filters) == 0 || in.Filters[0] != "region=华东" {
		t.Fatalf("filters = %v", in.Filters)
	}
	if in.MinScore < ConfidenceThreshold {
		t.Fatalf("min score %.2f below threshold for an exact question", in.MinScore)
	}
}

func TestParseMonthGrainAndWindow(t *testing.T) {
	p := New(catalog.Fixture())
	in := p.Parse("本月按月的毛利")
	if in.Grain != model.GrainMonth {
		t.Fatalf("grain = %q", in.Grain)
	}
	assertContains(t, in.Measures, "gross_profit")
}

func TestParseLowConfidenceTriggersClarificationSignal(t *testing.T) {
	p := New(catalog.Fixture())
	// No governed measure alias appears; the default-measure heuristic fills
	// order_count at a deliberately low confidence score, signaling a follow-up.
	in := p.Parse("订单最近的规模有多少")

	low := 0
	for _, m := range in.Mentions {
		if m.FieldName != "" && m.Score < ConfidenceThreshold {
			low++
		}
	}
	if low == 0 {
		t.Fatal("expected at least one low-confidence mention")
	}
}

func TestGrainOrdering(t *testing.T) {
	if !model.GrainAtLeast(model.GrainDay, model.GrainDay) {
		t.Fatal("day should satisfy day")
	}
	if model.GrainAtLeast(model.GrainTotal, model.GrainDay) {
		t.Fatal("total grain must not satisfy day requirement")
	}
	if !model.GrainAtLeast(model.GrainHour, model.GrainDay) {
		t.Fatal("hour is finer than day")
	}
}

func assertContains(t *testing.T, list []string, want string) {
	t.Helper()
	for _, v := range list {
		if v == want {
			return
		}
	}
	t.Fatalf("%q not found in %v", want, list)
}
