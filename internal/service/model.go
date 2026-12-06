package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image/png"

	"redaction-gateway/internal/domain"
)

type ModelRequest struct {
	Model    string
	ImagePNG []byte
	Manifest *domain.RedactionManifest
}

type ModelResult struct {
	Model       string
	ImageSHA256 string
	ImageBytes  int
	RegionCount int
	Summary     string
}

type ModelClient interface {
	Invoke(context.Context, ModelRequest) (ModelResult, error)
}

type MockModelClient struct{}

func NewMockModelClient() MockModelClient {
	return MockModelClient{}
}

func (MockModelClient) Invoke(_ context.Context, request ModelRequest) (ModelResult, error) {
	if len(request.ImagePNG) == 0 {
		return ModelResult{}, fmt.Errorf("mock model received empty image")
	}
	if _, err := png.Decode(bytes.NewReader(request.ImagePNG)); err != nil {
		return ModelResult{}, fmt.Errorf("mock model rejected non-PNG redacted image: %w", err)
	}
	sum := sha256.Sum256(request.ImagePNG)
	regionCount := 0
	if request.Manifest != nil {
		regionCount = len(request.Manifest.Regions)
	}
	model := request.Model
	if model == "" {
		model = "local-mock-model-v1"
	}
	return ModelResult{
		Model:       model,
		ImageSHA256: hex.EncodeToString(sum[:]),
		ImageBytes:  len(request.ImagePNG),
		RegionCount: regionCount,
		Summary:     fmt.Sprintf("mock model accepted redacted PNG (%d bytes, %d retained regions)", len(request.ImagePNG), regionCount),
	}, nil
}
