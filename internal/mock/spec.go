// Package mock 用标准库 image 绘制确定性的柱状图与折线图截图，
// 并携带每张图的源数据（Data 层地面真值），供读数核对与演练断言使用。
package mock

import (
	"image"
	"image/color"
)

// 调色板：轴/文字用中性深色，系列色彼此可分。
var (
	ColInk       = color.RGBA{R: 35, G: 39, B: 47, A: 255}
	ColGrid      = color.RGBA{R: 233, G: 236, B: 241, A: 255}
	ColBlue      = color.RGBA{R: 37, G: 99, B: 235, A: 255}
	ColOrange    = color.RGBA{R: 249, G: 115, B: 22, A: 255}
	ColGreen     = color.RGBA{R: 22, G: 163, B: 74, A: 255}
	ColCover     = color.RGBA{R: 215, G: 219, B: 227, A: 255}
	ColCoverEdge = color.RGBA{R: 182, G: 188, B: 200, A: 255}
)

// SeriesSpec 描述一个系列及其源数据（Data 层）。
type SeriesSpec struct {
	Name   string
	Color  color.RGBA
	Values []float64
}

// Occlusion 描述一个被遮挡的柱体（系列下标 + 类目下标）。
type Occlusion struct {
	SeriesIndex   int
	CategoryIndex int
}

// ChartSpec 是一张 mock 图表截图的完整规格。
type ChartSpec struct {
	ID          string // mock 规格 ID（渲染/注册用）
	ChartID     string // 逻辑图表 ID（换版不变）
	Version     string // v1 / v2
	Kind        string // bar | line
	Title       string
	Width       int
	Height      int
	UIScale     int // 字体与图元缩放：高清 2，低分辨率 1
	Categories  []string
	YTicks      []float64 // 升序的 y 轴标签值
	Series      []SeriesSpec
	LowRes      bool
	Broken      bool // 裁剪掉坐标轴的失败截图
	LegendRight bool
	Occlusions  []Occlusion
	Note        string
}

// LegendBox 是图例项的精确布局（渲染期产物，供测试核对）。
type LegendBox struct {
	Name      string
	Color     color.RGBA
	Swatch    image.Rectangle
	TextTop   int
	TextScale int
}

// BarBox 是一根柱体的精确布局。
type BarBox struct {
	SeriesIndex   int
	CategoryIndex int
	Series        string
	Category      string
	Color         color.RGBA
	Rect          image.Rectangle
	ValueY        int // 柱顶对应的像素行
}

// PointBox 是折线顶点的精确布局。
type PointBox struct {
	SeriesIndex   int
	CategoryIndex int
	Series        string
	Category      string
	Color         color.RGBA
	X, Y          int
}

// Layout 是由规格推导的确定性像素布局。
type Layout struct {
	Spec      *ChartSpec
	Scale     int
	AxisX     int
	AxisY     int
	Plot      image.Rectangle
	TickLen   int
	SwatchW   int
	SwatchH   int
	LineWidth int
	MarkerR   int
	TitleY    int
	LegendY   int
	CategoryX []int
	YTickY    []int
	BarWidth  int
	BarGap    int
	Legend    []LegendBox
	Bars      []BarBox
	Points    []PointBox
}

// yValueToPixel 把 y 轴数值映射为像素行（值越大行越小）。
func (l Layout) yValueToPixel(v float64) int {
	lo := l.Spec.YTicks[0]
	hi := l.Spec.YTicks[len(l.Spec.YTicks)-1]
	span := hi - lo
	if span == 0 {
		return l.AxisY
	}
	ratio := (v - lo) / span
	y := float64(l.AxisY) - ratio*float64(l.AxisY-l.Plot.Min.Y)
	return int(y + 0.5)
}

// Layout 计算整图几何：边距、轴、刻度位置、类目中心、柱体/点位与图例框。
func (s ChartSpec) Layout() Layout {
	ui := s.UIScale
	if ui < 1 {
		ui = 1
	}
	ml := 30 + 18*ui
	mr := 10 + 6*ui
	mt := 34 + 26*ui
	mb := 26 + 16*ui
	axisX := ml
	axisY := s.Height - mb
	plot := image.Rect(ml, mt, s.Width-mr, axisY)

	l := Layout{
		Spec:      &s,
		Scale:     ui,
		AxisX:     axisX,
		AxisY:     axisY,
		Plot:      plot,
		TickLen:   6 + 2*ui,
		SwatchW:   12 + 6*ui,
		SwatchH:   8 + 4*ui,
		LineWidth: 1 + ui,
		MarkerR:   3 + 2*ui,
		TitleY:    8 * ui,
		LegendY:   8*ui + 7*ui + 12,
	}

	for _, tv := range s.YTicks {
		l.YTickY = append(l.YTickY, l.yValueToPixel(tv))
	}

	nCat := len(s.Categories)
	slot := plot.Dx() / nCat
	for i := 0; i < nCat; i++ {
		l.CategoryX = append(l.CategoryX, plot.Min.X+slot*i+slot/2)
	}

	if s.Kind == "bar" {
		m := len(s.Series)
		l.BarGap = 4 + 2*ui
		l.BarWidth = int(float64(slot) * 0.62 / float64(m))
		if l.BarWidth < 6 {
			l.BarWidth = 6
		}
		for j, ser := range s.Series {
			for i, cat := range s.Categories {
				cx := l.CategoryX[i] + (j-(m-1)/2)*(l.BarWidth+l.BarGap)
				top := l.yValueToPixel(ser.Values[i])
				rect := image.Rect(cx-l.BarWidth/2, top, cx-l.BarWidth/2+l.BarWidth, axisY+1)
				l.Bars = append(l.Bars, BarBox{
					SeriesIndex: j, CategoryIndex: i, Series: ser.Name, Category: cat,
					Color: ser.Color, Rect: rect, ValueY: top,
				})
			}
		}
	}

	if s.Kind == "line" {
		for j, ser := range s.Series {
			for i, cat := range s.Categories {
				l.Points = append(l.Points, PointBox{
					SeriesIndex: j, CategoryIndex: i, Series: ser.Name, Category: cat,
					Color: ser.Color, X: l.CategoryX[i], Y: l.yValueToPixel(ser.Values[i]),
				})
			}
		}
	}

	l.Legend = l.buildLegendBoxes()
	return l
}

func (l Layout) buildLegendBoxes() []LegendBox {
	ui := l.Scale
	type item struct {
		box LegendBox
		w   int
	}
	items := make([]item, 0, len(l.Spec.Series))
	blockW := 0
	gap := 16 + 8*ui
	for _, ser := range l.Spec.Series {
		textW := textWidth(ser.Name, ui)
		w := l.SwatchW + 6*ui + textW
		swY := l.LegendY + (7*ui-l.SwatchH)/2
		if swY < l.LegendY-2 {
			swY = l.LegendY - 2
		}
		items = append(items, item{
			box: LegendBox{
				Name: ser.Name, Color: ser.Color,
				Swatch:  image.Rect(0, swY, l.SwatchW, swY+l.SwatchH),
				TextTop: l.LegendY, TextScale: ui,
			},
			w: w,
		})
		blockW += w
	}
	blockW += gap * (len(items) - 1)
	x := l.AxisX
	if l.Spec.LegendRight {
		x = l.Plot.Max.X - blockW
	}
	for i := range items {
		items[i].box.Swatch = items[i].box.Swatch.Add(image.Pt(x, 0))
		items[i].box.TextTop = l.LegendY
		l.Legend = append(l.Legend, items[i].box)
		x += items[i].w + gap
	}
	return l.Legend
}

func textWidth(s string, scale int) int {
	return len(s)*6*scale - scale
}

// DefaultSpecs 返回承载柱状与折线图的本地 mock 规格集。
func DefaultSpecs() []ChartSpec {
	return []ChartSpec{
		{
			ID: "bar-high", ChartID: "bar-quarterly", Version: "v1", Kind: "bar",
			Title: "QUARTERLY REVENUE", Width: 960, Height: 600, UIScale: 2,
			Categories: []string{"Q1", "Q2", "Q3", "Q4"},
			YTicks:     []float64{0, 20, 40, 60, 80, 100},
			Series: []SeriesSpec{
				{Name: "REVENUE", Color: ColBlue, Values: []float64{62, 78, 69, 95}},
				{Name: "COST", Color: ColOrange, Values: []float64{41, 48, 52, 61}},
			},
			Note: "高清柱状图：轴刻度 0..100 步长 20，双系列分组柱。",
		},
		{
			ID: "bar-v2", ChartID: "bar-quarterly", Version: "v2", Kind: "bar",
			Title: "QUARTERLY REVENUE", Width: 1000, Height: 640, UIScale: 2,
			LegendRight: true,
			Categories:  []string{"Q1", "Q2", "Q3", "Q4"},
			YTicks:      []float64{0, 20, 40, 60, 80, 100},
			Series: []SeriesSpec{
				{Name: "REVENUE", Color: ColBlue, Values: []float64{71, 84, 77, 96}},
				{Name: "COST", Color: ColOrange, Values: []float64{44, 50, 55, 63}},
			},
			Note: "同一图表换版截图：尺寸/边距/图例位置变化，源数据更新。",
		},
		{
			ID: "bar-low", ChartID: "bar-low-res", Version: "v1", Kind: "bar",
			Title: "QTR SALES", Width: 300, Height: 190, UIScale: 1, LowRes: true,
			Categories: []string{"Q1", "Q2", "Q3", "Q4"},
			YTicks:     []float64{0, 20, 40, 60, 80, 100},
			Series: []SeriesSpec{
				{Name: "REVENUE", Color: ColBlue, Values: []float64{63, 77, 68, 92}},
				{Name: "COST", Color: ColOrange, Values: []float64{38, 45, 50, 58}},
			},
			Note: "低分辨率小图：每单位像素密度低，刻度读数必须量化并降级置信度。",
		},
		{
			ID: "line-high", ChartID: "monthly-trend", Version: "v1", Kind: "line",
			Title: "MONTHLY TREND", Width: 960, Height: 600, UIScale: 2,
			Categories: []string{"M1", "M2", "M3", "M4", "M5", "M6"},
			YTicks:     []float64{0, 20, 40, 60, 80, 100},
			Series: []SeriesSpec{
				{Name: "ALPHA", Color: ColBlue, Values: []float64{55, 62, 58, 71, 68, 80}},
				{Name: "BETA", Color: ColGreen, Values: []float64{40, 46, 52, 49, 60, 66}},
			},
			Note: "高清折线图：双系列带标记点。",
		},
		{
			ID: "line-low", ChartID: "monthly-trend-low", Version: "v1", Kind: "line",
			Title: "MONTHLY", Width: 320, Height: 200, UIScale: 1, LowRes: true,
			Categories: []string{"M1", "M2", "M3", "M4", "M5", "M6"},
			YTicks:     []float64{0, 20, 40, 60, 80, 100},
			Series: []SeriesSpec{
				{Name: "ALPHA", Color: ColBlue, Values: []float64{52, 60, 57, 68, 64, 78}},
				{Name: "BETA", Color: ColGreen, Values: []float64{30, 36, 42, 39, 48, 53}},
			},
			Note: "低分辨率折线图：点位像素稀疏，读数按刻度粒度量化。",
		},
		{
			ID: "bar-occluded", ChartID: "bar-occluded", Version: "v1", Kind: "bar",
			Title: "OCCLUDED CHART", Width: 960, Height: 600, UIScale: 2,
			Categories: []string{"Q1", "Q2", "Q3", "Q4"},
			YTicks:     []float64{0, 20, 40, 60, 80, 100},
			Series: []SeriesSpec{
				{Name: "REVENUE", Color: ColBlue, Values: []float64{62, 78, 69, 95}},
				{Name: "COST", Color: ColOrange, Values: []float64{41, 48, 52, 61}},
			},
			Occlusions: []Occlusion{{SeriesIndex: 0, CategoryIndex: 2}},
			Note:       "Q3 的 REVENUE 柱被灰色浮层遮挡，该点位必须读取失败且不得输出数值。",
		},
		{
			ID: "bar-broken", ChartID: "bar-broken", Version: "v1", Kind: "bar",
			Title: "CROPPED EXPORT", Width: 480, Height: 320, UIScale: 2, Broken: true,
			Categories: []string{"Q1", "Q2", "Q3", "Q4"},
			YTicks:     []float64{0, 20, 40, 60, 80, 100},
			Series: []SeriesSpec{
				{Name: "REVENUE", Color: ColBlue, Values: []float64{62, 78, 69, 95}},
				{Name: "COST", Color: ColOrange, Values: []float64{41, 48, 52, 61}},
			},
			Note: "坐标轴与刻度被裁掉的截图：轴几何读取失败，全部读数阻断。",
		},
	}
}

// Registry 按 ID 提供规格。
type Registry struct {
	specs map[string]ChartSpec
	order []string
}

// NewRegistry 使用默认规格集构建注册表。
func NewRegistry() *Registry {
	return NewRegistryFrom(DefaultSpecs())
}

// NewRegistryFrom 用给定规格构建注册表。
func NewRegistryFrom(specs []ChartSpec) *Registry {
	r := &Registry{specs: make(map[string]ChartSpec, len(specs))}
	for _, sp := range specs {
		if _, exists := r.specs[sp.ID]; !exists {
			r.order = append(r.order, sp.ID)
		}
		r.specs[sp.ID] = sp
	}
	return r
}

// Get 返回规格。
func (r *Registry) Get(id string) (ChartSpec, bool) {
	sp, ok := r.specs[id]
	return sp, ok
}

// IDs 返回按注册顺序的规格 ID。
func (r *Registry) IDs() []string { return append([]string(nil), r.order...) }
