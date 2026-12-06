package imaging

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"redaction-gateway/internal/domain"
)

type RedactionResult struct {
	PNG         []byte
	MaskedRects []domain.Rect
	Width       int
	Height      int
}

func RedactToPNG(source image.Image, regions []domain.Region) (*RedactionResult, error) {
	if source == nil {
		return nil, fmt.Errorf("source image is nil")
	}
	bounds := source.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return nil, fmt.Errorf("source image has empty bounds")
	}

	canvas := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(canvas, canvas.Bounds(), source, bounds.Min, draw.Src)

	maskedRects := make([]domain.Rect, 0, len(regions))
	for index := range regions {
		region := regions[index]
		if err := region.Rect.Validate(bounds); err != nil {
			return nil, fmt.Errorf("region %s: %w", region.ID, err)
		}
		rectangle := region.Rect.ImageRect()
		draw.Draw(canvas, rectangle, image.NewUniform(color.Black), rectangle.Min, draw.Src)
		maskedRects = append(maskedRects, region.Rect)
	}

	var buffer bytes.Buffer
	encoder := png.Encoder{CompressionLevel: png.DefaultCompression}
	if err := encoder.Encode(&buffer, canvas); err != nil {
		return nil, fmt.Errorf("encode redacted PNG: %w", err)
	}

	return &RedactionResult{
		PNG:         buffer.Bytes(),
		MaskedRects: maskedRects,
		Width:       bounds.Dx(),
		Height:      bounds.Dy(),
	}, nil
}

func DecodePNG(data []byte) (image.Image, error) {
	image, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return image, nil
}
