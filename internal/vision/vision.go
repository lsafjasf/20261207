// Package vision 提供标准库图像解码与像素几何辅助。
package vision

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"math"
)

// DecodePNG 解码 PNG 并统一转换为 *image.RGBA。
func DecodePNG(r io.Reader) (*image.RGBA, error) {
	img, err := png.Decode(r)
	if err != nil {
		return nil, err
	}
	return ToRGBA(img), nil
}

// DecodePNGBytes 解码 PNG 字节。
func DecodePNGBytes(b []byte) (*image.RGBA, error) {
	return DecodePNG(bytes.NewReader(b))
}

// ToRGBA 把任意 image.Image 绘制到 RGBA 画布。
func ToRGBA(img image.Image) *image.RGBA {
	b := img.Bounds()
	if rgba, ok := img.(*image.RGBA); ok {
		return rgba
	}
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

// RGB 取出 8 位通道。
func RGB(c color.Color) (r, g, b uint8) {
	rr, gg, bb, _ := c.RGBA()
	return uint8(rr >> 8), uint8(gg >> 8), uint8(bb >> 8)
}

// ColorDist 返回两个颜色的 RGB 欧氏距离。
func ColorDist(a, b color.Color) float64 {
	ar, ag, ab := RGB(a)
	br, bg, bb := RGB(b)
	dr := float64(ar) - float64(br)
	dg := float64(ag) - float64(bg)
	db := float64(ab) - float64(bb)
	return math.Sqrt(dr*dr + dg*dg + db*db)
}

// Hex 把颜色格式化为 #RRGGBB。
func Hex(c color.Color) string {
	r, g, b := RGB(c)
	return "#" + formatHex(r) + formatHex(g) + formatHex(b)
}

func formatHex(v uint8) string {
	const hexd = "0123456789abcdef"
	return string([]byte{hexd[v>>4], hexd[v&0x0f]})
}

// AvgColor 计算掩膜内像素的平均颜色。
func AvgColor(img *image.RGBA, rect image.Rectangle, match func(c color.Color) bool) (color.RGBA, int) {
	rect = rect.Intersect(img.Bounds())
	var sr, sg, sb, n int64
	for y := rect.Min.Y; y < rect.Max.Y; y++ {
		for x := rect.Min.X; x < rect.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if match != nil && !match(c) {
				continue
			}
			r, g, b := RGB(c)
			sr += int64(r)
			sg += int64(g)
			sb += int64(b)
			n++
		}
	}
	if n == 0 {
		return color.RGBA{}, 0
	}
	return color.RGBA{R: uint8(sr / n), G: uint8(sg / n), B: uint8(sb / n), A: 255}, int(n)
}

// InRect 判断点是否在矩形内。
func InRect(x, y int, r image.Rectangle) bool {
	return x >= r.Min.X && x < r.Max.X && y >= r.Min.Y && y < r.Max.Y
}
