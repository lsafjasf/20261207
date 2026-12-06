package detect

import (
	"context"
	"fmt"
	"image"

	"redaction-gateway/internal/domain"
	"redaction-gateway/internal/policy"
)

type ProposedRegion struct {
	Kind       domain.MaskKind
	Rect       domain.Rect
	Confidence float64
	Label      string
}

type Detector interface {
	Detect(context.Context, image.Image, domain.Purpose, policy.PurposeConfig) ([]ProposedRegion, error)
}

type MockDetector struct{}

func NewMockDetector() *MockDetector {
	return &MockDetector{}
}

func (d *MockDetector) Detect(
	_ context.Context,
	source image.Image,
	_ domain.Purpose,
	config policy.PurposeConfig,
) ([]ProposedRegion, error) {
	if source == nil {
		return nil, fmt.Errorf("mock detector requires an image")
	}
	bounds := source.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("mock detector received empty image")
	}

	classified := make([]uint8, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			red, green, blue, alpha := source.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			if alpha < 32768 {
				continue
			}
			r := uint8(red >> 8)
			g := uint8(green >> 8)
			b := uint8(blue >> 8)
			switch {
			case isPersonalMarker(r, g, b):
				classified[y*width+x] = 1
			case isInternalMarker(r, g, b):
				classified[y*width+x] = 2
			}
		}
	}

	components := findComponents(classified, width, height)
	regions := make([]ProposedRegion, 0, len(components))
	for index, component := range components {
		kind := domain.KindPersonalInfo
		label := "mock-personal-info"
		if component.kind == 2 {
			kind = domain.KindInternalID
			label = "mock-internal-identifier"
		}
		if !kindAllowed(config.AllowedKinds, kind) {
			continue
		}
		regions = append(regions, ProposedRegion{
			Kind:       kind,
			Rect:       domain.Rect{X: component.minX, Y: component.minY, Width: component.maxX - component.minX + 1, Height: component.maxY - component.minY + 1},
			Confidence: 0.98,
			Label:      fmt.Sprintf("%s-component-%d", label, index+1),
		})
	}
	return regions, nil
}

func isPersonalMarker(r, g, b uint8) bool {
	return r >= 220 && g <= 120 && b >= 110 && r-g >= 110 && b-g >= 35
}

func isInternalMarker(r, g, b uint8) bool {
	return g >= 130 && b >= 130 && r <= 110 && g-r >= 55 && b-r >= 55
}

type component struct {
	kind uint8
	minX int
	minY int
	maxX int
	maxY int
	area int
}

func findComponents(classified []uint8, width, height int) []component {
	visited := make([]bool, len(classified))
	components := make([]component, 0)
	neighborOffsets := []int{-width, width, -1, 1}

	for start := 0; start < len(classified); start++ {
		kind := classified[start]
		if kind == 0 || visited[start] {
			continue
		}

		current := component{kind: kind, minX: width, minY: height, maxX: -1, maxY: -1}
		queue := []int{start}
		visited[start] = true

		for len(queue) > 0 {
			index := queue[0]
			queue = queue[1:]
			x := index % width
			y := index / width
			current.area++
			if x < current.minX {
				current.minX = x
			}
			if y < current.minY {
				current.minY = y
			}
			if x > current.maxX {
				current.maxX = x
			}
			if y > current.maxY {
				current.maxY = y
			}

			for _, offset := range neighborOffsets {
				next := index + offset
				if next < 0 || next >= len(classified) || visited[next] || classified[next] != kind {
					continue
				}
				if offset == -1 && x == 0 || offset == 1 && x == width-1 {
					continue
				}
				visited[next] = true
				queue = append(queue, next)
			}
		}
		if current.area >= 16 {
			components = append(components, current)
		}
	}
	return components
}

func kindAllowed(allowed []domain.MaskKind, kind domain.MaskKind) bool {
	if len(allowed) == 0 {
		return true
	}
	for _, candidate := range allowed {
		if candidate == kind || candidate == domain.KindManualMask {
			return true
		}
	}
	return false
}
