package mock

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image/png"
	"os"
	"path/filepath"
)

// PNGResult 是一次 mock 截图生成结果。
type PNGResult struct {
	Spec      ChartSpec
	PNGBytes  []byte
	SHA256    string
	Width     int
	Height    int
	ImagePath string
}

// Encode 渲染并编码指定规格为 PNG。
func (r *Registry) Encode(id string) (PNGResult, error) {
	spec, ok := r.Get(id)
	if !ok {
		return PNGResult{}, &UnknownMockError{ID: id}
	}
	img := Render(spec)
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return PNGResult{}, err
	}
	sum := sha256.Sum256(buf.Bytes())
	return PNGResult{
		Spec:     spec,
		PNGBytes: buf.Bytes(),
		SHA256:   hex.EncodeToString(sum[:]),
		Width:    spec.Width,
		Height:   spec.Height,
	}, nil
}

// WriteScreenshot 把 PNG 写入 dir/<id>.png 并返回带路径的结果。
func (r *Registry) WriteScreenshot(id, dir string) (PNGResult, error) {
	res, err := r.Encode(id)
	if err != nil {
		return PNGResult{}, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return PNGResult{}, err
	}
	path := filepath.Join(dir, id+".png")
	if err := os.WriteFile(path, res.PNGBytes, 0o644); err != nil {
		return PNGResult{}, err
	}
	res.ImagePath = path
	return res, nil
}

// GroundTruth 按 (系列名, 类目) 查找源数据值（Data 层地面真值）。
func (s ChartSpec) GroundTruth(series, category string) (float64, bool) {
	for _, ser := range s.Series {
		if ser.Name != series {
			continue
		}
		for i, cat := range s.Categories {
			if cat == category && i < len(ser.Values) {
				return ser.Values[i], true
			}
		}
	}
	return 0, false
}

// UnknownMockError 表示未知 mock 规格 ID。
type UnknownMockError struct{ ID string }

func (e *UnknownMockError) Error() string { return "unknown mock chart id: " + e.ID }
