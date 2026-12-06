// Package compare 按区域指纹比较两版截图，输出颜色/结构分离的变化结论。
// 判定完全基于区域级信号，整体相似度仅作为参考字段，不参与结论。
package compare

import (
	"image"
	"math"
	"time"

	"visualhintwatch/internal/fingerprint"
	"visualhintwatch/internal/mock"
	"visualhintwatch/internal/review"
)

// Engine 承载一次扫描所需的图像、区域盒与阈值。
type Engine struct {
	Scene    mock.Scene
	OldImg   *image.RGBA
	NewImg   *image.RGBA
	Options  review.ThresholdOptions
	OldBoxes map[string]image.Rectangle
	NewBoxes map[string]image.Rectangle
}

// NewEngine 依据 scene 渲染两版截图并计算各区域的实际包围盒。
func NewEngine(scene mock.Scene) *Engine {
	oldImg := mock.Render(scene, "v1")
	newImg := mock.Render(scene, "v2")
	oldBoxes := make(map[string]image.Rectangle)
	newBoxes := make(map[string]image.Rectangle)
	for _, r := range mock.Regions() {
		oldBoxes[r.ID] = mock.RegionBox(scene, r.ID, "v1")
		newBoxes[r.ID] = mock.RegionBox(scene, r.ID, "v2")
	}
	return &Engine{
		Scene:    scene,
		OldImg:   oldImg,
		NewImg:   newImg,
		Options:  review.DefaultOptions(),
		OldBoxes: oldBoxes,
		NewBoxes: newBoxes,
	}
}

const reportNote = "判定基于区域指纹（颜色/结构分离）；整体相似度仅作参考，不能单独作为结论。"

// edgeShiftFloor 是边缘网格 RMS 的位移地板：
// 配合 edgeHash 精确比对，用于捕获 4px 级的细微布局漂移。
const edgeShiftFloor = 0.015

// Run 计算全部区域的指纹与距离，产出完整扫描报告。
func (e *Engine) Run() review.ScanReport {
	regions := make([]review.RegionReport, 0, len(mock.Regions()))
	var totalPixels, diffPixels int

	for _, r := range mock.Regions() {
		oldBox, okOld := e.OldBoxes[r.ID]
		newBox, okNew := e.NewBoxes[r.ID]
		report := review.RegionReport{
			RegionID:   r.ID,
			Name:       r.Name,
			PresentOld: okOld,
			PresentNew: okNew,
			BoxOld:     toBox(oldBox),
			BoxNew:     toBox(newBox),
		}

		if !okOld || !okNew {
			report.Kind = "missing"
			report.Changed = true
			regions = append(regions, report)
			continue
		}

		oldFP := fingerprint.Compute(e.OldImg, r.ID, oldBox)
		newFP := fingerprint.Compute(e.NewImg, r.ID, newBox)

		colorDist, colorNorm := colorDistance(oldFP.Color, newFP.Color)
		gridDist, structDist := structureDistance(oldFP.Structure, newFP.Structure)
		geom := geometryDistance(oldBox, newBox, e.Options.GeometryThreshold)
		pixelRatio := pixelDiffRatio(e.OldImg, e.NewImg, oldBox, newBox, e.Options.PixelThreshold)

		hashShifted := oldFP.Structure.EdgeHash != newFP.Structure.EdgeHash && gridDist > edgeShiftFloor
		colorChanged := colorDist > e.Options.ColorEuclideanThreshold
		structChanged := gridDist > e.Options.StructureThreshold ||
			structDist > e.Options.StructureThreshold || geom.Moved || hashShifted

		report.ColorDistance = colorDist
		report.ColorNorm = colorNorm
		report.StructureGridDistance = gridDist
		report.StructureDistance = structDist
		report.Geometry = geom
		report.PixelDiffRatio = pixelRatio
		report.FingerprintOld = oldFP
		report.FingerprintNew = newFP
		report.Kind = classify(colorChanged, structChanged)
		report.Changed = colorChanged || structChanged

		regions = append(regions, report)

		area := oldBox.Dx() * oldBox.Dy()
		totalPixels += area
		diffPixels += int(pixelRatio * float64(area))
	}

	overallDiff := 0.0
	if totalPixels > 0 {
		overallDiff = float64(diffPixels) / float64(totalPixels)
	}

	report := review.ScanReport{
		PageID:            e.Scene.PageID,
		BaselineVersion:   e.Scene.BaselineVersion,
		UpdatedVersion:    e.Scene.UpdatedVersion,
		BaselineLabel:     "更新前截图 v1（2026-11-20）",
		UpdatedLabel:      "更新后截图 v2（2026-12-07）",
		GeneratedAt:       time.Now().Format(time.RFC3339Nano),
		OverallSimilarity: 1 - overallDiff,
		OverallDiffRatio:  overallDiff,
		Note:              reportNote,
		Options:           e.Options,
		Regions:           regions,
		Summary:           summarize(regions),
	}
	return report
}

func classify(colorChanged, structChanged bool) string {
	switch {
	case colorChanged && structChanged:
		return "both"
	case colorChanged:
		return "color"
	case structChanged:
		return "structure"
	default:
		return "none"
	}
}

// colorDistance 返回平均 RGB 的欧氏距离与归一化（/441.67）距离。
func colorDistance(a, b fingerprint.ColorFP) (float64, float64) {
	if len(a.MeanRGB) != 3 || len(b.MeanRGB) != 3 {
		return 0, 0
	}
	sum := 0.0
	for i := 0; i < 3; i++ {
		d := a.MeanRGB[i] - b.MeanRGB[i]
		sum += d * d
	}
	dist := math.Sqrt(sum)
	return dist, dist / (255.0 * math.Sqrt(3))
}

// structureDistance 组合边缘网格距离与密度差异。
// 网格采用每格绝对差的平方均值再开方（RMS），
// 对局部布局漂移敏感，不会被大量空白格子稀释；密度差异补充整体布局变化。
func structureDistance(a, b fingerprint.StructureFP) (float64, float64) {
	n := len(a.EdgeGrid)
	if n == 0 || n != len(b.EdgeGrid) {
		return 0, 0
	}
	var gridSqSum float64
	for i := 0; i < n; i++ {
		d := a.EdgeGrid[i] - b.EdgeGrid[i]
		gridSqSum += d * d
	}
	gridDist := math.Sqrt(gridSqSum / float64(n))
	densityDelta := math.Abs(a.EdgeDensity - b.EdgeDensity)
	combined := gridDist + densityDelta
	if combined > 1 {
		combined = 1
	}
	return gridDist, combined
}

func geometryDistance(oldBox, newBox image.Rectangle, threshold float64) review.Geometry {
	dx := newBox.Min.X - oldBox.Min.X
	dy := newBox.Min.Y - oldBox.Min.Y
	dw := newBox.Dx() - oldBox.Dx()
	dh := newBox.Dy() - oldBox.Dy()

	// 用盒子短边归一化，避免长条区域（如顶部导航、页脚）把小幅位移摊薄到不可见。
	shortSide := math.Min(float64(oldBox.Dx()), float64(oldBox.Dy()))
	if shortSide == 0 {
		shortSide = 1
	}
	moveMag := math.Sqrt(float64(dx*dx + dy*dy + dw*dw + dh*dh))
	norm := moveMag / shortSide

	return review.Geometry{
		DX:    dx,
		DY:    dy,
		DW:    dw,
		DH:    dh,
		Norm:  norm,
		Moved: norm > threshold,
	}
}

// pixelDiffRatio 对齐到同一坐标空间后逐像素比较，
// 仅作为辅助证据，阈值以下的灰度波动不计入差异。
func pixelDiffRatio(oldImg, newImg *image.RGBA, oldBox, newBox image.Rectangle, pixelThreshold int) float64 {
	union := oldBox.Union(newBox)
	if union.Empty() {
		return 0
	}
	var diff, total int
	for y := union.Min.Y; y < union.Max.Y; y++ {
		for x := union.Min.X; x < union.Max.X; x++ {
			total++
			pt := image.Pt(x, y)
			if !pt.In(oldBox) || !pt.In(newBox) {
				diff++
				continue
			}
			a := oldImg.RGBAAt(x, y)
			b := newImg.RGBAAt(x, y)
			if channelDelta(a.R, b.R)+channelDelta(a.G, b.G)+channelDelta(a.B, b.B) > pixelThreshold {
				diff++
			}
		}
	}
	if total == 0 {
		return 0
	}
	return float64(diff) / float64(total)
}

func channelDelta(a, b uint8) int {
	d := int(a) - int(b)
	if d < 0 {
		return -d
	}
	return d
}

func summarize(regions []review.RegionReport) review.ScanSummary {
	s := review.ScanSummary{RegionsTotal: len(regions)}
	for _, r := range regions {
		if !r.Changed {
			continue
		}
		s.RegionsChanged++
		switch r.Kind {
		case "color":
			s.ColorChanges++
		case "structure":
			s.StructureChanges++
		case "both":
			s.BothChanges++
			s.ColorChanges++
			s.StructureChanges++
		case "missing":
			if !r.PresentOld {
				s.AddedRegions++
			}
			if !r.PresentNew {
				s.MissingRegions++
			}
		}
	}
	return s
}

func toBox(r image.Rectangle) review.Box {
	return review.Box{X: r.Min.X, Y: r.Min.Y, W: r.Dx(), H: r.Dy()}
}
