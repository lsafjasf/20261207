// Package mock 用标准库 image 生成两版控制台首页截图，
// 并在 v2 中注入颜色变化与像素级布局漂移，供区域指纹比对演练使用。
package mock

import (
	"image"
	"image/color"
)

// 画布与内容常量，与演练数据保持一致。
const (
	CanvasW = 960
	CanvasH = 600
	MarginX = 48
)

// Region 描述一个命名区域在页面上的包围盒与语义角色。
type Region struct {
	ID   string
	Name string
	Box  image.Rectangle
}

// Regions 返回页面固定的六个区域定义。
func Regions() []Region {
	return []Region{
		{ID: "topbar", Name: "顶部导航栏", Box: image.Rect(0, 0, 960, 64)},
		{ID: "status-badge", Name: "服务状态徽标", Box: image.Rect(760, 96, 880, 128)},
		{ID: "hero-title", Name: "Hero 标题与副标题", Box: image.Rect(48, 108, 608, 180)},
		{ID: "cta-primary", Name: "主操作按钮", Box: image.Rect(48, 196, 248, 248)},
		{ID: "feature-card", Name: "特性卡片", Box: image.Rect(48, 300, 348, 520)},
		{ID: "footer", Name: "页脚版权", Box: image.Rect(0, 556, 960, 600)},
	}
}

// DiffSpec 描述从 v1 到 v2 注入的差异。零值表示该区域不变。
type DiffSpec struct {
	// Recolor 为 true 时把区域主色整体替换为 NewColor。
	Recolor  bool
	NewColor color.RGBA
	// ShiftX/ShiftY 让区域内容整体平移的像素数（包围盒同步移动）。
	ShiftX int
	ShiftY int
	// ResizeW/ResizeH 调整区域内容尺寸（像素，负值表示缩小）。
	ResizeW int
	ResizeH int
	// InnerDrift 让区域内部元素发生小幅漂移，但包围盒保持不变。
	InnerDrift image.Point
	// InnerWiden 让区域内部条形元素加宽的像素数（包围盒保持不变）。
	InnerWiden int
}

// Scene 汇总一次演练的全部差异注入参数。
type Scene struct {
	PageID          string
	BaselineVersion string
	UpdatedVersion  string
	Diffs           map[string]DiffSpec
	// FailUpdate 为 true 时描述服务对 hint-cta-primary 注入更新失败。
	FailUpdate bool
}

// DefaultScene 复现演练场景：
// 徽标绿变红、Hero 标题下移 8px、按钮变色并位移缩小、卡片内部 4px 漂移。
func DefaultScene() Scene {
	return Scene{
		PageID:          "console-home",
		BaselineVersion: "v1-2026-11-20",
		UpdatedVersion:  "v2-2026-12-07",
		FailUpdate:      true,
		Diffs: map[string]DiffSpec{
			"status-badge": {Recolor: true, NewColor: color.RGBA{R: 220, G: 38, B: 38, A: 255}},
			"cta-primary": {
				Recolor:  true,
				NewColor: color.RGBA{R: 13, G: 148, B: 136, A: 255},
				ShiftX:   8,
				ShiftY:   8,
				ResizeW:  -8,
			},
			"feature-card": {InnerDrift: image.Pt(4, 0)},
			"topbar":       {InnerDrift: image.Pt(4, 0)},
			"hero-title":   {ShiftY: 8, InnerWiden: 16},
		},
	}
}

func mustHex(s string) color.RGBA {
	c, err := parseHex(s)
	if err != nil {
		panic(err)
	}
	return c
}

// 语义色板，集中管理便于两版截图复用。
var (
	colPageBG     = mustHex("#F8FAFC")
	colWhite      = mustHex("#FFFFFF")
	colBrandBlue  = mustHex("#2563EB")
	colGreen      = mustHex("#16A34A")
	colRed        = mustHex("#DC2626")
	colInk        = mustHex("#1E293B")
	colGrayText   = mustHex("#64748B")
	colLightGray  = mustHex("#E2E8F0")
	colIconBlueBg = mustHex("#DBEAFE")
)
