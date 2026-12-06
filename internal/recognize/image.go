package recognize

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

// WritePageImage 生成一张占位 PNG，模拟手写页面的原始图像。
func WritePageImage(dir, pageID string, width, height int, seed int) (string, error) {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	fill(img, color.RGBA{R: 250, G: 246, B: 235, A: 255})
	// 用确定性伪随机画几条“墨迹”线，保证同一页面每次生成结果一致。
	rng := newRNG(int64(seed))
	for row := 0; row < 8; row++ {
		y := 40 + row*((height-60)/8)
		drawScribbleLine(img, rng, 30, width-30, y)
	}
	name := pageID + ".png"
	path := filepath.Join(dir, "images", name)
	return path, encodePNG(path, img)
}

// WriteInkCrop 按笔迹框裁剪出局部图像，确认后仍保留原始笔迹区域。
func WriteInkCrop(dir, pageID, wordID string, box image.Rectangle, seed int) (string, error) {
	img := image.NewRGBA(image.Rect(0, 0, box.Dx(), box.Dy()))
	fill(img, color.RGBA{R: 252, G: 250, B: 244, A: 255})
	rng := newRNG(int64(seed) + int64(box.Min.X)*7 + int64(box.Min.Y))
	drawScribbleLine(img, rng, 2, box.Dx()-2, box.Dy()/2)
	name := pageID + "_" + wordID + ".png"
	path := filepath.Join(dir, "images", name)
	return path, encodePNG(path, img)
}

func fill(img *image.RGBA, c color.Color) {
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			img.Set(x, y, c)
		}
	}
}

func drawScribbleLine(img *image.RGBA, rng *rngState, x0, x1, y int) {
	ink := color.RGBA{R: 30, G: 36, B: 48, A: 255}
	for x := x0; x < x1; x++ {
		jitter := rng.intn(7) - 3
		img.Set(x, y+jitter, ink)
		if rng.intn(3) == 0 {
			img.Set(x, y+jitter+1, ink)
		}
	}
}

func encodePNG(path string, img image.Image) error {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o600)
}

type rngState struct{ state uint64 }

func newRNG(seed int64) *rngState {
	return &rngState{state: uint64(seed) + 0x9e3779b97f4a7c15}
}

func (r *rngState) intn(n int) int {
	// xorshift64*，避免依赖 math/rand 的全局种子。
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return int((x * 0x2545f4914f6cdd1d) % uint64(n))
}
