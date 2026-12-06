package recognize

import "notescribe/internal/model"

// InputToken 是 mock 识别器从页面图像中“读出”的原始 token。
type InputToken struct {
	Token string
	BBox  model.BBox
}

// Sample 描述一个本地 mock 页面样本。
type Sample struct {
	Kind       string
	Title      string
	Width      int
	Height     int
	PageNumber int
	Tokens     []InputToken
}

// Samples 返回潦草与中英混写两类样本。
func Samples() []Sample {
	return []Sample{
		{
			Kind:       "scribble",
			Title:      "潦草会议记录（符号/缩写密集）",
			Width:      640,
			Height:     520,
			PageNumber: 1,
			Tokens: []InputToken{
				{Token: "mtg", BBox: model.BBox{X: 40, Y: 52, Width: 72, Height: 30}},
				{Token: "rec", BBox: model.BBox{X: 124, Y: 52, Width: 60, Height: 30}},
				{Token: "w/", BBox: model.BBox{X: 196, Y: 52, Width: 44, Height: 30}},
				{Token: "team", BBox: model.BBox{X: 252, Y: 52, Width: 78, Height: 30}},
				{Token: "q4", BBox: model.BBox{X: 40, Y: 112, Width: 48, Height: 30}},
				{Token: "~", BBox: model.BBox{X: 100, Y: 112, Width: 34, Height: 30}},
				{Token: "30", BBox: model.BBox{X: 146, Y: 112, Width: 40, Height: 30}},
				{Token: "w/o", BBox: model.BBox{X: 200, Y: 112, Width: 58, Height: 30}},
				{Token: "approval", BBox: model.BBox{X: 270, Y: 112, Width: 110, Height: 30}},
				{Token: "->", BBox: model.BBox{X: 40, Y: 172, Width: 50, Height: 30}},
				{Token: "follow", BBox: model.BBox{X: 102, Y: 172, Width: 82, Height: 30}},
				{Token: "&", BBox: model.BBox{X: 196, Y: 172, Width: 36, Height: 30}},
				{Token: "rec2", BBox: model.BBox{X: 244, Y: 172, Width: 68, Height: 30}},
				{Token: "????", BBox: model.BBox{X: 320, Y: 172, Width: 80, Height: 30}},
			},
		},
		{
			Kind:       "mixed",
			Title:      "中英混写技术备忘",
			Width:      640,
			Height:     520,
			PageNumber: 2,
			Tokens: []InputToken{
				{Token: "rec", BBox: model.BBox{X: 40, Y: 60, Width: 60, Height: 30}},
				{Token: "symbols", BBox: model.BBox{X: 112, Y: 60, Width: 104, Height: 30}},
				{Token: "识别", BBox: model.BBox{X: 228, Y: 60, Width: 64, Height: 30}},
				{Token: "mtg", BBox: model.BBox{X: 40, Y: 124, Width: 72, Height: 30}},
				{Token: "笔记", BBox: model.BBox{X: 124, Y: 124, Width: 64, Height: 30}},
				{Token: "&", BBox: model.BBox{X: 200, Y: 124, Width: 36, Height: 30}},
				{Token: "tasks", BBox: model.BBox{X: 248, Y: 124, Width: 78, Height: 30}},
				{Token: "w/", BBox: model.BBox{X: 40, Y: 188, Width: 44, Height: 30}},
				{Token: "context", BBox: model.BBox{X: 96, Y: 188, Width: 100, Height: 30}},
				{Token: "上下文", BBox: model.BBox{X: 208, Y: 188, Width: 72, Height: 30}},
				{Token: "####", BBox: model.BBox{X: 300, Y: 188, Width: 70, Height: 30}},
			},
		},
	}
}
