package font

import (
	"image"
	"image/color"
	"sort"
)

// CharResult 是单个字符的解码结果。
type CharResult struct {
	Char       rune    `json:"char"`
	Confidence float64 `json:"confidence"`
	X0         int     `json:"x0"`
	X1         int     `json:"x1"`
}

// DecodeResult 是一个文本条带的解码结果。
type DecodeResult struct {
	Text       string       `json:"text"`
	Confidence float64      `json:"confidence"`
	Scale      int          `json:"scale"`
	Chars      []CharResult `json:"chars"`
}

// IsInk 判断像素是否为深色文字/轴线墨迹（中性深色，排除彩色系列与浅灰网格）。
func IsInk(c color.Color) bool {
	r, g, b, a := c.RGBA()
	if a < 20000 {
		return false
	}
	r >>= 8
	g >>= 8
	b >>= 8
	return r < 115 && g < 120 && b < 130
}

// mask 是二值点阵。
type mask struct {
	w, h int
	bits []bool
}

func (m *mask) at(x, y int) bool { return m.bits[y*m.w+x] }

// DecodeBand 对指定矩形条带做列投影分割 + 同表模板匹配。
// 条带内应只包含一行文本；返回的置信度用于失败详情与读数置信度。
func DecodeBand(img *image.RGBA, band image.Rectangle) DecodeResult {
	res := DecodeResult{Scale: 1}
	if band.Empty() || img == nil {
		return res
	}
	band = band.Intersect(img.Bounds())
	colInk := make([]int, band.Dx())
	for x := band.Min.X; x < band.Max.X; x++ {
		for y := band.Min.Y; y < band.Max.Y; y++ {
			if IsInk(img.RGBAAt(x, y)) {
				colInk[x-band.Min.X]++
			}
		}
	}
	type run struct{ x0, x1 int }
	var runs []run
	inRun := false
	for i, cnt := range colInk {
		if cnt > 0 && !inRun {
			runs = append(runs, run{x0: band.Min.X + i})
			inRun = true
		}
		if cnt == 0 && inRun {
			runs[len(runs)-1].x1 = band.Min.X + i
			inRun = false
		}
	}
	if inRun {
		runs[len(runs)-1].x1 = band.Max.X
	}
	if len(runs) == 0 {
		return res
	}

	maxH := 0
	for _, rn := range runs {
		h := inkHeight(img, rn, band.Min.Y, band.Max.Y)
		if h > maxH {
			maxH = h
		}
	}
	scale := (maxH + 6) / 7
	if scale < 1 {
		scale = 1
	}
	if scale > 4 {
		scale = 4
	}
	res.Scale = scale

	confSum := 0.0
	for _, rn := range runs {
		m := extractMask(img, rn, band.Min.Y, band.Max.Y)
		ch, conf := matchMask(m, scale)
		res.Text += string(ch)
		res.Chars = append(res.Chars, CharResult{Char: ch, Confidence: conf, X0: rn.x0, X1: rn.x1})
		confSum += conf
	}
	res.Confidence = confSum / float64(len(runs))
	return res
}

func inkHeight(img *image.RGBA, rn struct{ x0, x1 int }, y0, y1 int) int {
	top, bottom := -1, -1
	for y := y0; y < y1; y++ {
		for x := rn.x0; x < rn.x1; x++ {
			if IsInk(img.RGBAAt(x, y)) {
				if top < 0 || y < top {
					top = y
				}
				if y > bottom {
					bottom = y
				}
				break
			}
		}
	}
	if top < 0 {
		return 0
	}
	return bottom - top + 1
}

func extractMask(img *image.RGBA, rn struct{ x0, x1 int }, y0, y1 int) *mask {
	top, bottom := y1, y0-1
	for y := y0; y < y1; y++ {
		for x := rn.x0; x < rn.x1; x++ {
			if IsInk(img.RGBAAt(x, y)) {
				if y < top {
					top = y
				}
				if y > bottom {
					bottom = y
				}
				break
			}
		}
	}
	if bottom < top {
		return &mask{}
	}
	w, h := rn.x1-rn.x0, bottom-top+1
	m := &mask{w: w, h: h, bits: make([]bool, w*h)}
	for y := top; y <= bottom; y++ {
		for x := rn.x0; x < rn.x1; x++ {
			if IsInk(img.RGBAAt(x, y)) {
				m.bits[(y-top)*w+(x-rn.x0)] = true
			}
		}
	}
	return m
}

// templateMask 把字形表按 scale 放大并裁剪到墨迹包围盒。
func templateMask(g Glyph, scale int) *mask {
	minR, maxR, minC, maxC := 7, -1, 5, -1
	for r := 0; r < 7; r++ {
		for c := 0; c < 5; c++ {
			if g[r][c] == '#' {
				if r < minR {
					minR = r
				}
				if r > maxR {
					maxR = r
				}
				if c < minC {
					minC = c
				}
				if c > maxC {
					maxC = c
				}
			}
		}
	}
	if maxR < 0 {
		return &mask{}
	}
	tw, th := (maxC-minC+1)*scale, (maxR-minR+1)*scale
	m := &mask{w: tw, h: th, bits: make([]bool, tw*th)}
	for r := minR; r <= maxR; r++ {
		for c := minC; c <= maxC; c++ {
			if g[r][c] != '#' {
				continue
			}
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					x := (c-minC)*scale + dx
					y := (r-minR)*scale + dy
					m.bits[y*tw+x] = true
				}
			}
		}
	}
	return m
}

func matchMask(m *mask, scale int) (rune, float64) {
	bestRune, bestScore := rune('?'), -1.0
	type cand struct {
		ch rune
		tm *mask
	}
	cands := make([]cand, 0, len(Table))
	for ch, g := range Table {
		tm := templateMask(g, scale)
		if tm.w != m.w || tm.h != m.h {
			continue
		}
		cands = append(cands, cand{ch, tm})
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].ch < cands[j].ch })
	for _, cd := range cands {
		diff := 0
		total := m.w * m.h
		for i := range m.bits {
			if m.bits[i] != cd.tm.bits[i] {
				diff++
			}
		}
		score := 1 - float64(diff)/float64(total)
		if score > bestScore {
			bestScore, bestRune = score, cd.ch
		}
	}
	if bestScore < 0.85 {
		return '?', bestScore
	}
	return bestRune, bestScore
}
