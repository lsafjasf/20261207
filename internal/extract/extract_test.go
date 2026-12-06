package extract_test

import (
	"testing"

	"github.com/lsafjasf/20261207/internal/extract"
	"github.com/lsafjasf/20261207/internal/mock"
)

func extractSpec(t *testing.T, id string) *extract.Extraction {
	t.Helper()
	reg := mock.NewRegistry()
	spec, ok := reg.Get(id)
	if !ok {
		t.Fatalf("unknown mock %s", id)
	}
	img := mock.Render(spec)
	return extract.Extract(img)
}

func TestExtractBarHigh(t *testing.T) {
	ex := extractSpec(t, "bar-high")
	if !ex.OK || len(ex.Failures) != 0 {
		t.Fatalf("bar-high should extract cleanly: OK=%v failures=%+v", ex.OK, ex.Failures)
	}
	y := ex.YAxis
	if !y.Detected || y.Mapping.TickStep != 20 || len(y.Ticks) != 6 {
		t.Fatalf("bad y axis: %+v", y)
	}
	if y.Mapping.Residual > 0.5 {
		t.Fatalf("tick mapping residual too large: %.3f", y.Mapping.Residual)
	}
	wantY := map[string]float64{"0": 0, "20": 20, "40": 40, "60": 60, "80": 80, "100": 100}
	for _, tk := range y.Ticks {
		want, ok := wantY[tk.Label]
		if !ok || !tk.DecodeOK || tk.Value != want {
			t.Fatalf("unexpected y tick %+v", tk)
		}
	}
	gotCats := []string{}
	for _, tk := range ex.XAxis.Ticks {
		gotCats = append(gotCats, tk.Category)
	}
	if len(gotCats) != 4 || gotCats[0] != "Q1" || gotCats[3] != "Q4" {
		t.Fatalf("x categories = %v", gotCats)
	}
	if len(ex.Legend) != 2 || ex.Legend[0].Name != "REVENUE" || ex.Legend[1].Name != "COST" {
		t.Fatalf("legend = %+v", ex.Legend)
	}
	if ex.Legend[0].Hex != "#2563eb" || ex.Legend[1].Hex != "#f97316" {
		t.Fatalf("legend colors wrong: %s %s", ex.Legend[0].Hex, ex.Legend[1].Hex)
	}
	if len(ex.BarHits) != 8 || len(ex.PointHits) != 0 {
		t.Fatalf("bar hits=%d point hits=%d", len(ex.BarHits), len(ex.PointHits))
	}
	if len(ex.Regions) < 20 {
		t.Fatalf("regions too few: %d", len(ex.Regions))
	}
}

func TestExtractLineHighPoints(t *testing.T) {
	ex := extractSpec(t, "line-high")
	if !ex.OK {
		t.Fatalf("line-high extract failed: %+v", ex.Failures)
	}
	if len(ex.PointHits) != 12 {
		t.Fatalf("expected 12 line points, got %d", len(ex.PointHits))
	}
	if len(ex.BarHits) != 0 {
		t.Fatalf("line chart must not produce bar hits: %d", len(ex.BarHits))
	}
	// 用提取映射反算 M6 ALPHA 顶点，应接近真值 80。
	var alphaM6 *extract.Hit
	for i := range ex.PointHits {
		h := ex.PointHits[i]
		if h.Hex == "#2563eb" && h.X == ex.XAxis.Ticks[5].Pixel {
			alphaM6 = &h
		}
	}
	if alphaM6 == nil {
		t.Fatal("ALPHA M6 point not found")
	}
	v := ex.YAxis.Mapping.Slope*float64(alphaM6.Y) + ex.YAxis.Mapping.Intercept
	if v < 78 || v > 82 {
		t.Fatalf("ALPHA M6 mapped value %.2f outside [78,82]", v)
	}
}

func TestExtractLowResMarksLowDensity(t *testing.T) {
	for _, id := range []string{"bar-low", "line-low"} {
		ex := extractSpec(t, id)
		if !ex.OK {
			t.Fatalf("%s should still extract geometry: %+v", id, ex.Failures)
		}
		if ex.YAxis.Mapping.PxPerUnit >= 2.0 {
			t.Fatalf("%s expected low px/unit, got %.2f", id, ex.YAxis.Mapping.PxPerUnit)
		}
	}
}

func TestExtractBrokenReportsFailures(t *testing.T) {
	ex := extractSpec(t, "bar-broken")
	if ex.OK {
		t.Fatal("broken crop must not be OK")
	}
	codes := map[string]bool{}
	for _, f := range ex.Failures {
		codes[f.Code] = true
	}
	if !codes["axis_y_not_found"] || !codes["axis_x_not_found"] {
		t.Fatalf("expected axis failure codes, got %v", codes)
	}
	if len(ex.BarHits) != 0 || len(ex.PointHits) != 0 {
		t.Fatal("broken chart without axes must not yield coordinate hits")
	}
	// 图例仍可从像素提取，证明失败是分阶段、带详情的。
	if len(ex.Legend) != 2 {
		t.Fatalf("legend should still be detected: %d", len(ex.Legend))
	}
}

func TestExtractOccludedHasSevenBars(t *testing.T) {
	ex := extractSpec(t, "bar-occluded")
	if !ex.OK {
		t.Fatalf("occluded chart axes still readable: %+v", ex.Failures)
	}
	if len(ex.BarHits) != 7 {
		t.Fatalf("expected 7 visible bars (one occluded), got %d", len(ex.BarHits))
	}
}

func TestExtractV2DifferentGeometry(t *testing.T) {
	v1 := extractSpec(t, "bar-high")
	v2 := extractSpec(t, "bar-v2")
	if v2.Width != 1000 || v2.Height != 640 {
		t.Fatalf("v2 dimensions = %dx%d", v2.Width, v2.Height)
	}
	if v1.Width == v2.Width {
		t.Fatal("v1/v2 canvas dimensions should differ")
	}
	if !v2.OK || len(v2.BarHits) != 8 {
		t.Fatalf("v2 extraction bad: ok=%v bars=%d failures=%+v", v2.OK, len(v2.BarHits), v2.Failures)
	}
}
