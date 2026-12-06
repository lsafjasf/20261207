// Package fingerprint 为截图区域计算颜色/结构分离的指纹，
// 并提供两个版本指纹之间的量化距离，支撑“颜色或结构任一变化即判定失真”。
package fingerprint

import (
	"hash/fnv"
	"image"

	"visualhintwatch/internal/review"
)

const (
	// histBinsPerChannel 每通道量化档位，4096 = 16^3。
	histBinsPerChannel = 16
	histTotalBins      = histBinsPerChannel * histBinsPerChannel * histBinsPerChannel
	// edgeGridW/edgeGridH 是结构边缘网格的固定分辨率。
	edgeGridW = 48
	edgeGridH = 24
)

// ColorFP 汇总区域颜色指纹。
type ColorFP struct {
	MeanRGB     []float64 `json:"meanRgb"`
	DominantHex string    `json:"dominantHex"`
	Histogram   []int     `json:"histogram"`
	Samples     int       `json:"samples"`
}

// StructureFP 汇总区域结构指纹。
type StructureFP struct {
	EdgeGrid    []float64 `json:"edgeGrid"`
	GridW       int       `json:"gridW"`
	GridH       int       `json:"gridH"`
	EdgeHash    uint64    `json:"edgeHash"`
	InkDensity  float64   `json:"inkDensity"`
	EdgeDensity float64   `json:"edgeDensity"`
}

// Fingerprint 是单个区域的完整指纹。
type Fingerprint struct {
	RegionID    string      `json:"regionId"`
	Box         review.Box  `json:"box"`
	Color       ColorFP     `json:"color"`
	Structure   StructureFP `json:"structure"`
	ContentHash string      `json:"contentHash"`
}

// Compute 对图像中 box 覆盖的区域计算指纹。
func Compute(img *image.RGBA, regionID string, box image.Rectangle) Fingerprint {
	box = box.Intersect(img.Bounds())
	pixels := extractPixels(img, box)

	colorFP := computeColor(pixels)
	structureFP := computeStructure(pixels, box.Dx(), box.Dy())

	h := fnv.New64a()
	_, _ = h.Write([]byte(regionID))
	_, _ = h.Write([]byte{byte(box.Min.X), byte(box.Min.Y)})

	return Fingerprint{
		RegionID:    regionID,
		Box:         review.Box{X: box.Min.X, Y: box.Min.Y, W: box.Dx(), H: box.Dy()},
		Color:       colorFP,
		Structure:   structureFP,
		ContentHash: fnvHex(regionID, box, colorFP.MeanRGB),
	}
}

type rgb struct{ r, g, b uint8 }

func extractPixels(img *image.RGBA, box image.Rectangle) [][]rgb {
	w, h := box.Dx(), box.Dy()
	out := make([][]rgb, h)
	for y := 0; y < h; y++ {
		row := make([]rgb, w)
		for x := 0; x < w; x++ {
			c := img.RGBAAt(box.Min.X+x, box.Min.Y+y)
			row[x] = rgb{r: c.R, g: c.G, b: c.B}
		}
		out[y] = row
	}
	return out
}

func computeColor(pixels [][]rgb) ColorFP {
	var sumR, sumG, sumB uint64
	hist := make([]int, histTotalBins)
	dominant := make(map[int]int)

	for _, row := range pixels {
		for _, p := range row {
			sumR += uint64(p.r)
			sumG += uint64(p.g)
			sumB += uint64(p.b)
			bucket := colorBucket(p.r, p.g, p.b)
			hist[bucket]++
			dominant[bucket]++
		}
	}

	n := len(pixels) * maxWidth(pixels)
	if n == 0 {
		return ColorFP{MeanRGB: []float64{0, 0, 0}, Histogram: hist}
	}

	mean := []float64{
		float64(sumR) / float64(n),
		float64(sumG) / float64(n),
		float64(sumB) / float64(n),
	}

	domBucket, domCount := 0, -1
	for bucket, count := range dominant {
		if count > domCount {
			domBucket, domCount = bucket, count
		}
	}

	return ColorFP{
		MeanRGB:     mean,
		DominantHex: bucketHex(domBucket),
		Histogram:   hist,
		Samples:     n,
	}
}

func maxWidth(pixels [][]rgb) int {
	if len(pixels) == 0 {
		return 0
	}
	return len(pixels[0])
}

func colorBucket(r, g, b uint8) int {
	ri := int(r) * histBinsPerChannel / 256
	gi := int(g) * histBinsPerChannel / 256
	bi := int(b) * histBinsPerChannel / 256
	return ri*histBinsPerChannel*histBinsPerChannel + gi*histBinsPerChannel + bi
}

func bucketHex(bucket int) string {
	bi := bucket % histBinsPerChannel
	gi := (bucket / histBinsPerChannel) % histBinsPerChannel
	ri := bucket / (histBinsPerChannel * histBinsPerChannel)
	r := uint8((ri*256 + 128) / histBinsPerChannel)
	g := uint8((gi*256 + 128) / histBinsPerChannel)
	b := uint8((bi*256 + 128) / histBinsPerChannel)
	return hexRGB(r, g, b)
}

func hexRGB(r, g, b uint8) string {
	const digits = "0123456789ABCDEF"
	out := []byte{'#', 0, 0, 0, 0, 0, 0}
	for i, v := range []uint8{r, g, b} {
		out[1+i*2] = digits[v>>4]
		out[2+i*2] = digits[v&0x0F]
	}
	return string(out)
}

// computeStructure 用灰度差分检测边缘，再量化到固定网格，
// 使结构比较对颜色整体替换不敏感、对布局漂移敏感。
func computeStructure(pixels [][]rgb, w, h int) StructureFP {
	if w < 2 || h < 2 {
		return StructureFP{EdgeGrid: make([]float64, edgeGridW*edgeGridH), GridW: edgeGridW, GridH: edgeGridH}
	}

	luma := make([][]float64, h)
	var inkSum float64
	for y := 0; y < h; y++ {
		luma[y] = make([]float64, w)
		for x := 0; x < w; x++ {
			p := pixels[y][x]
			l := 0.299*float64(p.r) + 0.587*float64(p.g) + 0.114*float64(p.b)
			luma[y][x] = l
			if l < 200 {
				inkSum++
			}
		}
	}

	edge := make([][]float64, h)
	gridAcc := make([]float64, edgeGridW*edgeGridH)
	gridCnt := make([]int, edgeGridW*edgeGridH)
	var edgeSum float64

	for y := 1; y < h-1; y++ {
		edge[y] = make([]float64, w)
		for x := 1; x < w-1; x++ {
			gx := luma[y][x+1] - luma[y][x-1]
			gy := luma[y+1][x] - luma[y-1][x]
			mag := gx*gx + gy*gy
			if mag > 64*64 {
				mag = 64 * 64
			}
			e := mag / (64.0 * 64.0)
			edge[y][x] = e
			edgeSum += e

			gxCell := x * edgeGridW / w
			gyCell := y * edgeGridH / h
			idx := gyCell*edgeGridW + gxCell
			gridAcc[idx] += e
			gridCnt[idx]++
		}
	}

	grid := make([]float64, edgeGridW*edgeGridH)
	hash := fnv.New64a()
	for i := range grid {
		if gridCnt[i] > 0 {
			grid[i] = gridAcc[i] / float64(gridCnt[i])
		}
		if grid[i] > 0.05 {
			_, _ = hash.Write([]byte{byte(i >> 8), byte(i)})
		}
	}

	total := w * h
	return StructureFP{
		EdgeGrid:    grid,
		GridW:       edgeGridW,
		GridH:       edgeGridH,
		EdgeHash:    hash.Sum64(),
		InkDensity:  inkSum / float64(total),
		EdgeDensity: edgeSum / float64(total),
	}
}

func fnvHex(regionID string, box image.Rectangle, mean []float64) string {
	h := fnv.New64a()
	_, _ = h.Write([]byte(regionID))
	for _, v := range mean {
		var buf [8]byte
		bits := uint64(v)
		for i := 0; i < 8; i++ {
			buf[i] = byte(bits >> (i * 8))
		}
		_, _ = h.Write(buf[:])
	}
	_, _ = h.Write([]byte{byte(box.Min.X), byte(box.Min.Y), byte(box.Max.X), byte(box.Max.Y)})
	return toHex16(h.Sum64())
}

func toHex16(v uint64) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 16)
	for i := 0; i < 16; i++ {
		out[15-i] = digits[v&0x0F]
		v >>= 4
	}
	return string(out)
}
