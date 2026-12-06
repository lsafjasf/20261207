// Package read 把提取到的坐标几何映射为带置信度的读数。
//
// 硬性纪律：
//   - 轴映射不可用 / 点位坐标找不到时，Estimate 为 nil、状态 blocked，绝不输出数值；
//   - 低分辨率刻度（每单位像素密度过低或刻度间距过小）强制按刻度粒度量化，
//     置信度封顶 low，不允许输出小数级“精确值”；
//   - 高清图也只是视觉估算：给出原始映射值、报告值、粒度与区间，并标注置信因素。
package read

import (
	"math"

	"github.com/lsafjasf/20261207/internal/chart"
)

const (
	// MinPxPerUnit 低于该像素密度视为低分辨率刻度。
	MinPxPerUnit = 2.0
	// MinPxPerTickSpacing 相邻刻度像素间距低于该值同样视为低分辨率。
	MinPxPerTickSpacing = 18.0
	// PixelSigmaPx 是点位/柱顶定位的保守像素误差。
	PixelSigmaPx = 1.5
	// HighConfidenceThreshold 高分档阈值。
	HighConfidenceThreshold = 0.80
	// MediumConfidenceThreshold 中分档阈值。
	MediumConfidenceThreshold = 0.55
)

// Resolution 描述轴刻度的分辨率等级与报告粒度。
type Resolution struct {
	LowRes      bool
	PxPerUnit   float64
	TickStep    float64
	Quantum     float64
	Decimals    int
	Uncertainty float64
	Grade       string // high | low
}

// AssessResolution 根据拟合映射评估分辨率并决定报告粒度。
func AssessResolution(m MappingLike) Resolution {
	pxPerUnit := m.PxPerUnit()
	tickStep := m.TickStep()
	pxPerTick := m.PxPerTick()
	low := pxPerUnit > 0 && pxPerUnit < MinPxPerUnit || pxPerTick > 0 && pxPerTick < MinPxPerTickSpacing
	uncertainty := PixelSigmaPx
	if pxPerUnit > 0 {
		uncertainty = PixelSigmaPx / pxPerUnit
	}
	r := Resolution{LowRes: low, PxPerUnit: pxPerUnit, TickStep: tickStep, Uncertainty: uncertainty, Grade: "high"}
	if low {
		r.Grade = "low"
		// 低分辨率刻度：直接按标注刻度步长取整，不制造小数精度。
		r.Quantum = tickStep
		if r.Quantum <= 0 {
			r.Quantum = 1
		}
		r.Decimals = 0
		return r
	}
	switch {
	case uncertainty >= 1.0:
		r.Quantum, r.Decimals = 1, 0
	case uncertainty >= 0.1:
		r.Quantum, r.Decimals = 0.1, 1
	default:
		r.Quantum, r.Decimals = 0.01, 2
	}
	return r
}

// MappingLike 抽象 OCR 拟合映射与人工校准映射。
type MappingLike interface {
	ValueAt(pixel float64) float64
	PxPerUnit() float64
	TickStep() float64
	PxPerTick() float64
}

// LinearMapping 是线性映射 value = slope*pixel + intercept。
type LinearMapping struct {
	Slope      float64
	Intercept  float64
	TickStepV  float64
	PxPerTickV float64
}

func (m LinearMapping) ValueAt(pixel float64) float64 { return m.Slope*pixel + m.Intercept }
func (m LinearMapping) PxPerUnit() float64 {
	if m.Slope == 0 {
		return 0
	}
	return math.Abs(1 / m.Slope)
}
func (m LinearMapping) TickStep() float64  { return m.TickStepV }
func (m LinearMapping) PxPerTick() float64 { return m.PxPerTickV }

// RoundTo 按 quantum 取整。
func RoundTo(v, quantum float64) float64 {
	if quantum <= 0 {
		return v
	}
	return math.Round(v/quantum) * quantum
}

// RoundDecimals 四舍五入到指定小数位。
func RoundDecimals(v float64, decimals int) float64 {
	pow := math.Pow(10, float64(decimals))
	return math.Round(v*pow) / pow
}

// LevelForScore 把分数映射为置信度档位；低分辨率强制不超过 low。
func LevelForScore(score float64, forceLow bool) chart.ConfidenceLevel {
	if forceLow {
		return chart.ConfLow
	}
	switch {
	case score >= HighConfidenceThreshold:
		return chart.ConfHigh
	case score >= MediumConfidenceThreshold:
		return chart.ConfMedium
	default:
		return chart.ConfLow
	}
}

// ClampScore 限制分数范围。
func ClampScore(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 0.99 {
		return 0.99
	}
	return math.Round(v*100) / 100
}
