// Package chart 定义图表截图读数服务的领域模型。
//
// 核心纪律：每一条读数都把三层信息分开存放——
//   - Data      ：图表源数据（仅本地 mock 提供的地面真值 / 人工录入），是精确值；
//   - Coordinate：从截图像素中测得的几何坐标（轴、刻度、图例色块、柱体/点位）；
//   - Estimate  ：用坐标与校准映射得到的视觉估算，永远带置信度与不确定性。
//
// 坐标读取失败时 Estimate 必须为 nil，任何结论都不得从中生成精确数值。
package chart

import "time"

// Rect 是原图坐标系下的像素矩形（左上角 + 宽高语义用 Min/Max 表示）。
type Rect struct {
	MinX int `json:"x"`
	MinY int `json:"y"`
	MaxX int `json:"x2"`
	MaxY int `json:"y2"`
}

func (r Rect) Width() int  { return r.MaxX - r.MinX }
func (r Rect) Height() int { return r.MaxY - r.MinY }
func (r Rect) Center() (int, int) {
	return (r.MinX + r.MaxX) / 2, (r.MinY + r.MaxY) / 2
}

// Point 是原图中的像素点。
type Point struct {
	X int `json:"x"`
	Y int `json:"y"`
}

// Failure 是带阶段与细节的失败记录，随报告与输出一起展示。
type Failure struct {
	Code      string `json:"code"`                 // 稳定错误码，如 axis_not_found
	Stage     string `json:"stage"`                // extract | calibrate | read | conclude | store
	Message   string `json:"message"`              // 面向人的中文说明
	Detail    string `json:"detail,omitempty"`     // 技术细节（像素、颜色、解码串等）
	ReadingID string `json:"reading_id,omitempty"` // 点位级失败时关联读数
}

// ConfidenceLevel 是读数置信度的分档。
type ConfidenceLevel string

const (
	ConfHigh    ConfidenceLevel = "high"    // 高清、刻度充足、几何稳定
	ConfMedium  ConfidenceLevel = "medium"  // 基本可读但存在明显误差源
	ConfLow     ConfidenceLevel = "low"     // 低分辨率刻度 / 量化读数
	ConfBlocked ConfidenceLevel = "blocked" // 坐标读取失败，无数值
)

// 读数状态。
const (
	StatusOK              = "ok"                // 正常视觉估算
	StatusQuantizedLowRes = "quantized_low_res" // 低分辨率刻度量化读数
	StatusManualCorrected = "manual_corrected"  // 人工修正
	StatusBlocked         = "blocked"           // 坐标读取失败，Estimate 为 nil
)

// ConfidenceFactor 描述影响置信度的一个可解释因素。
type ConfidenceFactor struct {
	Code   string  `json:"code"`
	Detail string  `json:"detail"`
	Impact float64 `json:"impact"` // 对分数的加减贡献（约 -1..1）
}

// Confidence 是读数置信度：分数 + 分档 + 可解释因素。
type Confidence struct {
	Level   ConfidenceLevel    `json:"level"`
	Score   float64            `json:"score"`
	Factors []ConfidenceFactor `json:"factors"`
}

// ChartVersion 表示一张截图的一个版本（按内容哈希绑定）。
type ChartVersion struct {
	ID        string    `json:"id"`       // 确定性 ID：cv-<chartID>-<version>
	ChartID   string    `json:"chart_id"` // 逻辑图表 ID，换版时保持不变
	Version   string    `json:"version"`  // 版本标签，如 v1 / v2
	Kind      string    `json:"kind"`     // bar | line
	Title     string    `json:"title"`
	MockID    string    `json:"mock_id"`    // 本地 mock 规格 ID
	ImagePath string    `json:"image_path"` // 原始截图 PNG 路径
	SHA256    string    `json:"sha256"`
	Width     int       `json:"width"`
	Height    int       `json:"height"`
	ParentID  string    `json:"parent_id,omitempty"`
	Status    string    `json:"status"` // active | superseded
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Region 是原图上的一个区域（轴、刻度、图例、柱体、点位等），按版本保存。
type Region struct {
	ID         string  `json:"id"`
	VersionID  string  `json:"version_id"`
	Kind       string  `json:"kind"` // plot_area|axis|tick_y|tick_x|label|legend|legend_swatch|bar|line_point|occluded_slot
	Rect       Rect    `json:"rect"`
	Label      string  `json:"label,omitempty"`
	Series     string  `json:"series,omitempty"`
	Category   string  `json:"category,omitempty"`
	Color      string  `json:"color,omitempty"`
	DetectedBy string  `json:"detected_by"` // pixel-projection | color-component | font-ocr | expected-slot
	Confidence float64 `json:"confidence"`
}

// TickInfo 是单个刻度的几何与解码结果。
type TickInfo struct {
	Pixel    int     `json:"pixel"` // y 刻度为行坐标，x 刻度为列坐标
	Label    string  `json:"label"` // OCR 解码出的原始文本
	Value    float64 `json:"value"` // 数值轴标签值（x 类目可为 0 并用 Category）
	Category string  `json:"category,omitempty"`
	OCRConf  float64 `json:"ocr_confidence"`
	DecodeOK bool    `json:"decode_ok"`
}

// AxisReport 是轴范围提取结果。
type AxisReport struct {
	Axis          string     `json:"axis"` // y | x
	Detected      bool       `json:"detected"`
	LineRect      *Rect      `json:"line_rect,omitempty"`
	PlotRect      *Rect      `json:"plot_rect,omitempty"`
	Ticks         []TickInfo `json:"ticks"`
	Min           float64    `json:"min"`
	Max           float64    `json:"max"`
	TickStep      float64    `json:"tick_step"`
	PxPerTick     float64    `json:"px_per_tick"`
	PxPerUnit     float64    `json:"px_per_unit"`
	ValuePerPx    float64    `json:"value_per_px"` // 线性映射斜率（y 轴为负）
	Intercept     float64    `json:"intercept"`
	LinearResid   float64    `json:"linear_residual"` // 最大拟合残差（单位）
	LowResTicks   bool       `json:"low_resolution_ticks"`
	MappingSource string     `json:"mapping_source"` // ocr_ticks | manual_calibration
	Confidence    Confidence `json:"confidence"`
	Failures      []Failure  `json:"failures,omitempty"`
}

// LegendEntry 是图例提取结果：色块坐标/颜色 + 解码名称。
type LegendEntry struct {
	Name        string  `json:"name"`
	ColorHex    string  `json:"color_hex"`
	SwatchRect  Rect    `json:"swatch_rect"`
	TextConf    float64 `json:"text_confidence"`
	NameDecoded bool    `json:"name_decoded"`
}

// Estimate 是坐标映射得到的视觉估算（坐标→数值）。
type Estimate struct {
	RawValue   float64 `json:"raw_value"` // 直接线性映射值，不对外当作精度结论
	Value      float64 `json:"value"`     // 按分辨率策略取整/量化后的报告值
	Unit       string  `json:"unit"`
	Quantum    float64 `json:"quantum"`       // 报告粒度
	Decimals   int     `json:"decimals"`      // 允许的小数位
	IntervalLo float64 `json:"interval_low"`  // 不确定性下界
	IntervalHi float64 `json:"interval_high"` // 不确定性上界
	Quantized  bool    `json:"quantized"`     // 是否触发低分辨率刻度量化
	Provenance string  `json:"provenance"`    // pixel | manual_calibration | manual_correction
}

// Reading 是单个点位/柱体的完整读数，三层信息齐备。
type Reading struct {
	ID         string     `json:"id"`
	VersionID  string     `json:"version_id"`
	ChartKind  string     `json:"chart_kind"` // bar | line
	Series     string     `json:"series"`
	Category   string     `json:"category"`
	Layer      string     `json:"layer"`                // 固定 visual_estimate
	Coordinate *Rect      `json:"coordinate,omitempty"` // 柱体包围盒或点位邻域（像素）
	Point      *Point     `json:"point,omitempty"`
	Axis       string     `json:"axis"`
	Estimate   *Estimate  `json:"estimate,omitempty"` // 坐标失败时为 nil
	Confidence Confidence `json:"confidence"`
	Status     string     `json:"status"` // ok | quantized_low_res | manual_corrected | blocked
	Failures   []Failure  `json:"failures,omitempty"`
}

// AccuracyCheck 把视觉读数与 mock 地面真值（Data 层）核对，仅用于验证，不参与读数生成。
type AccuracyCheck struct {
	ReadingID   string  `json:"reading_id"`
	Series      string  `json:"series"`
	Category    string  `json:"category"`
	Estimated   float64 `json:"estimated"`
	GroundTruth float64 `json:"ground_truth"`
	Error       float64 `json:"abs_error"`
	WithinTol   bool    `json:"within_tolerance"`
}

// AnalysisReport 是一次截图分析的完整输出（含失败详情与置信度）。
type AnalysisReport struct {
	ID            string        `json:"id"`
	VersionID     string        `json:"version_id"`
	ChartID       string        `json:"chart_id"`
	ChartKind     string        `json:"chart_kind"`
	Title         string        `json:"title"`
	ImageWidth    int           `json:"image_width"`
	ImageHeight   int           `json:"image_height"`
	AnalyzedAt    time.Time     `json:"analyzed_at"`
	ExtractOK     bool          `json:"extract_ok"`
	ReadOK        bool          `json:"read_ok"`
	YAxis         *AxisReport   `json:"y_axis,omitempty"`
	XAxis         *AxisReport   `json:"x_axis,omitempty"`
	Legend        []LegendEntry `json:"legend"`
	Readings      []Reading     `json:"readings"`
	Regions       []Region      `json:"regions"`
	Failures      []Failure     `json:"failures"`
	CalibrationID string        `json:"calibration_id,omitempty"`
	Summary       ReportSummary `json:"summary"`
}

// ReportSummary 是报告的计数摘要。
type ReportSummary struct {
	ReadingsTotal     int `json:"readings_total"`
	ReadingsOK        int `json:"readings_ok"`
	ReadingsQuantized int `json:"readings_quantized_low_res"`
	ReadingsBlocked   int `json:"readings_blocked"`
	ConfHigh          int `json:"confidence_high"`
	ConfMedium        int `json:"confidence_medium"`
	ConfLow           int `json:"confidence_low"`
	FailureCount      int `json:"failure_count"`
}

// CalibPoint 是人工校准点：像素坐标与已知数值。
type CalibPoint struct {
	Pixel int     `json:"pixel"`
	Value float64 `json:"value"`
}

// Calibration 同时承载两类人工校准记录：
//   - kind=axis：人工给出轴上 (像素, 数值) 点，拟合像素↔数值映射；
//   - kind=reading_correction：人工直接修正某条读数的数值（解释为人工数据）。
type Calibration struct {
	ID          string       `json:"id"`
	VersionID   string       `json:"version_id"` // 严格绑定截图版本
	Kind        string       `json:"kind"`       // axis | reading_correction
	Axis        string       `json:"axis,omitempty"`
	Operator    string       `json:"operator"`
	Reason      string       `json:"reason"`
	Points      []CalibPoint `json:"points,omitempty"`
	ReadingID   string       `json:"reading_id,omitempty"`
	Original    float64      `json:"original_value,omitempty"`
	Corrected   float64      `json:"corrected_value,omitempty"`
	Slope       float64      `json:"slope,omitempty"`
	Intercept   float64      `json:"intercept,omitempty"`
	ResidualMax float64      `json:"residual_max,omitempty"`
	Status      string       `json:"status"` // active | rejected | stale
	Failures    []Failure    `json:"failures,omitempty"`
	CreatedAt   time.Time    `json:"created_at"`
}

// Claim 是解释文本中一条结构化数值主张，标明精度与置信度。
type Claim struct {
	ID         string          `json:"id"`
	ReadingID  string          `json:"reading_id"`
	Series     string          `json:"series"`
	Category   string          `json:"category"`
	Value      float64         `json:"value"`
	Decimals   int             `json:"decimals"`
	Precise    bool            `json:"precise"` // 低分辨率量化/阻断读数不得为 true
	Confidence ConfidenceLevel `json:"confidence"`
	Provenance string          `json:"provenance"`
	Note       string          `json:"note,omitempty"`
}

// Interpretation 是绑定到具体截图版本的解释文本（结论）。
type Interpretation struct {
	ID              string     `json:"id"`
	VersionID       string     `json:"version_id"`
	ChartID         string     `json:"chart_id"`
	Author          string     `json:"author"`
	Kind            string     `json:"kind"` // summary | failure | manual
	Text            string     `json:"text"`
	Claims          []Claim    `json:"claims"`
	BasisReadingIDs []string   `json:"basis_reading_ids"`
	Status          string     `json:"status"` // valid | stale
	StaleReason     string     `json:"stale_reason,omitempty"`
	Revision        int        `json:"revision"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	InvalidatedAt   *time.Time `json:"invalidated_at,omitempty"`
}
