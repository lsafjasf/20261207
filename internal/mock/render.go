package mock

import (
	"image"
	"image/color"
)

// Render 按 scene 生成一版截图。version 为 "v1" 时绘制基线，
// 其它值绘制注入差异后的更新版。
func Render(scene Scene, version string) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, CanvasW, CanvasH))
	fill(img, img.Bounds(), colPageBG)

	diff := func(id string) DiffSpec {
		if version == "v1" {
			return DiffSpec{}
		}
		return scene.Diffs[id]
	}

	drawTopbar(img, diff("topbar"))
	drawStatusBadge(img, diff("status-badge"))
	drawHeroTitle(img, diff("hero-title"))
	drawCTA(img, diff("cta-primary"))
	drawFeatureCard(img, diff("feature-card"))
	drawFooter(img)
	return img
}

// RegionBox 返回指定版本下区域的实际包围盒（考虑位移/尺寸调整）。
func RegionBox(scene Scene, regionID string, version string) image.Rectangle {
	for _, r := range Regions() {
		if r.ID != regionID {
			continue
		}
		box := r.Box
		if version == "v1" {
			return box
		}
		d := scene.Diffs[regionID]
		box = box.Add(image.Pt(d.ShiftX, d.ShiftY))
		box.Max.X += d.ResizeW
		box.Max.Y += d.ResizeH
		return box
	}
	return image.Rectangle{}
}

func drawTopbar(img *image.RGBA, d DiffSpec) {
	bar := image.Rect(0, 0, CanvasW, 64)
	fill(img, bar, colWhite)
	fill(img, image.Rect(0, 63, CanvasW, 64), colLightGray)

	logo := image.Rect(24, 18, 56, 46).Add(d.InnerDrift)
	fillRounded(img, logo, 8, colBrandBlue)
	label := image.Rect(64, 24, 168, 40).Add(d.InnerDrift)
	fillRounded(img, label, 4, colInk)

	nav := []string{"HOME", "PROJECTS", "DOCS"}
	startX := 640 + d.InnerDrift.X
	for i, name := range nav {
		x0 := startX + i*96
		textBar := image.Rect(x0, 26, x0+56, 38)
		fillRounded(img, textBar, 3, colGrayText)
		if name == "HOME" {
			fill(img, image.Rect(x0, 48, x0+56, 51), colBrandBlue)
		}
	}
	fillCircle(img, image.Pt(912+d.InnerDrift.X, 32), 14, colLightGray)
}

func drawStatusBadge(img *image.RGBA, d DiffSpec) {
	badge := image.Rect(760, 96, 880, 128)
	base := colGreen
	if d.Recolor {
		base = d.NewColor
	}
	fillRounded(img, badge, 16, base)
	inner := image.Rect(792, 108, 848, 116)
	fillRounded(img, inner, 3, colWhite)
}

func drawHeroTitle(img *image.RGBA, d DiffSpec) {
	off := image.Pt(d.ShiftX, d.ShiftY)
	title := image.Rect(MarginX, 116, 432, 148).Add(off)
	fillRounded(img, title, 4, colInk)

	subW := 432 + d.InnerWiden
	sub := image.Rect(MarginX, 158, MarginX+subW, 170).Add(off)
	fillRounded(img, sub, 3, colGrayText)

	noteW := 288 + d.InnerWiden
	note := image.Rect(MarginX, 178, MarginX+noteW, 186).Add(off)
	fillRounded(img, note, 3, colLightGray)
}

func drawCTA(img *image.RGBA, d DiffSpec) {
	btn := image.Rect(48, 196, 248, 248)
	base := colBrandBlue
	if d.Recolor {
		base = d.NewColor
	}
	btn = btn.Add(image.Pt(d.ShiftX, d.ShiftY))
	btn.Max.X += d.ResizeW
	btn.Max.Y += d.ResizeH
	fillRounded(img, btn, 10, base)
	label := image.Rect(btn.Min.X+40, btn.Min.Y+20, btn.Max.X-40, btn.Min.Y+32)
	fillRounded(img, label, 3, colWhite)
}

func drawFeatureCard(img *image.RGBA, d DiffSpec) {
	card := image.Rect(48, 300, 348, 520)
	fillRounded(img, card, 12, colWhite)
	fill(img, image.Rect(48, 519, 348, 520), colLightGray)

	iconBox := image.Rect(72, 324, 116, 368).Add(d.InnerDrift)
	fillRounded(img, iconBox, 8, colIconBlueBg)
	iconInner := image.Rect(84, 336, 104, 356).Add(d.InnerDrift)
	fillRounded(img, iconInner, 4, colBrandBlue)

	titleBar := image.Rect(128, 330, 280, 346).Add(d.InnerDrift)
	fillRounded(img, titleBar, 4, colInk)

	for i := 0; i < 3; i++ {
		y := 384 + i*24
		bar := image.Rect(72, y, 300, y+10)
		fillRounded(img, bar, 3, colGrayText)
	}
	miniBtn := image.Rect(72, 468, 140, 492)
	fillRounded(img, miniBtn, 6, colIconBlueBg)
}

func drawFooter(img *image.RGBA) {
	fill(img, image.Rect(0, 556, CanvasW, 557), colLightGray)
	copyBar := image.Rect(MarginX, 572, 288, 584)
	fillRounded(img, copyBar, 3, colGrayText)
}

func fill(img *image.RGBA, r image.Rectangle, c color.Color) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.Set(x, y, c)
		}
	}
}

// fillRounded 用逐点距离判定模拟圆角矩形，避免引入第三方依赖。
func fillRounded(img *image.RGBA, r image.Rectangle, radius int, c color.Color) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if insideRounded(x, y, r, radius) {
				img.Set(x, y, c)
			}
		}
	}
}

func insideRounded(x, y int, r image.Rectangle, radius int) bool {
	cx, cy := x, y
	check := func(cornerX, cornerY int) bool {
		dx := cx - cornerX
		dy := cy - cornerY
		return dx*dx+dy*dy > radius*radius
	}
	if x < r.Min.X+radius && y < r.Min.Y+radius && check(r.Min.X+radius, r.Min.Y+radius) {
		return false
	}
	if x >= r.Max.X-radius && y < r.Min.Y+radius && check(r.Max.X-radius-1, r.Min.Y+radius) {
		return false
	}
	if x < r.Min.X+radius && y >= r.Max.Y-radius && check(r.Min.X+radius, r.Max.Y-radius-1) {
		return false
	}
	if x >= r.Max.X-radius && y >= r.Max.Y-radius && check(r.Max.X-radius-1, r.Max.Y-radius-1) {
		return false
	}
	return true
}

func fillCircle(img *image.RGBA, center image.Point, radius int, c color.Color) {
	box := image.Rect(center.X-radius, center.Y-radius, center.X+radius, center.Y+radius)
	fillRounded(img, box, radius, c)
}

func parseHex(s string) (color.RGBA, error) {
	c := color.RGBA{A: 255}
	if len(s) != 7 || s[0] != '#' {
		return c, errBadHex
	}
	v, err := parseUintHex(s[1:])
	if err != nil {
		return c, err
	}
	c.R = uint8(v >> 16)
	c.G = uint8(v >> 8)
	c.B = uint8(v)
	return c, nil
}

var errBadHex = &hexError{"invalid hex color, expect #RRGGBB"}

type hexError struct{ msg string }

func (e *hexError) Error() string { return e.msg }

func parseUintHex(s string) (uint32, error) {
	var v uint32
	for _, ch := range s {
		v <<= 4
		switch {
		case ch >= '0' && ch <= '9':
			v |= uint32(ch - '0')
		case ch >= 'A' && ch <= 'F':
			v |= uint32(ch-'A') + 10
		case ch >= 'a' && ch <= 'f':
			v |= uint32(ch-'a') + 10
		default:
			return 0, errBadHex
		}
	}
	return v, nil
}
