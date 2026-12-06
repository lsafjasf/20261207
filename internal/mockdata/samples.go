// Package mockdata generates deterministic local image samples covering the
// transforms the service must bind against: re-encode, scale, rotation and
// crop. Nothing here performs network access.
package mockdata

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"

	"imagerebind/internal/imaging"
)

// Sample bundles one named variant with its expected transform kind.
type Sample struct {
	Name    string
	Format  string
	Kind    imaging.Kind
	Image   image.Image
	Encoded []byte
}

// BaseSize is the deterministic source canvas size.
const BaseSize = 96

// BuildBase draws a patterned 96x96 image so transforms can be verified by
// pixels rather than uniform colors.
func BuildBase() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, BaseSize, BaseSize))
	for y := 0; y < BaseSize; y++ {
		for x := 0; x < BaseSize; x++ {
			img.Set(x, y, color.RGBA{
				R: uint8((x * 7) % 256),
				G: uint8((y * 11) % 256),
				B: uint8((x + y) * 5 % 256),
				A: 255,
			})
		}
	}
	blocks := []struct {
		x, y, w, h int
		c          color.RGBA
	}{
		{8, 8, 24, 24, color.RGBA{255, 0, 0, 255}},
		{56, 20, 30, 18, color.RGBA{0, 255, 0, 255}},
		{24, 60, 40, 28, color.RGBA{0, 0, 255, 255}},
	}
	for _, b := range blocks {
		draw.Draw(img, image.Rect(b.x, b.y, b.x+b.w, b.y+b.h),
			&image.Uniform{C: b.c}, image.Point{}, draw.Src)
	}
	return img
}

// BuildSamples returns encoded variants plus the decoded base image.
func BuildSamples() (*imaging.DecodedImage, []Sample, error) {
	base := BuildBase()
	basePNG, err := imaging.Encode(base, "png", 0)
	if err != nil {
		return nil, nil, err
	}
	decoded, err := imaging.Decode(basePNG)
	if err != nil {
		return nil, nil, err
	}

	variants := []struct {
		name   string
		format string
		kind   imaging.Kind
		img    image.Image
	}{
		{"reencode", "jpeg", imaging.KindReencode, base},
		{"scale", "png", imaging.KindScale, resize(base, 48, 48)},
		{"rotate90", "png", imaging.KindRotate90, rotate90(base)},
		{"rotate180", "png", imaging.KindRotate180, rotate180(base)},
		{"crop", "png", imaging.KindCrop, crop(base, 16, 12, 64, 64)},
	}

	samples := make([]Sample, 0, len(variants))
	for _, v := range variants {
		raw, err := imaging.Encode(v.img, v.format, 90)
		if err != nil {
			return nil, nil, fmt.Errorf("encode %s: %w", v.name, err)
		}
		samples = append(samples, Sample{
			Name:    v.name,
			Format:  v.format,
			Kind:    v.kind,
			Image:   v.img,
			Encoded: raw,
		})
	}
	return decoded, samples, nil
}

func resize(src image.Image, w, h int) image.Image {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sx := x * sw / w
			sy := y * sh / h
			out.Set(x, y, src.At(src.Bounds().Min.X+sx, src.Bounds().Min.Y+sy))
		}
	}
	return out
}

func rotate90(src image.Image) image.Image {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.Set(h-1-y, x, src.At(src.Bounds().Min.X+x, src.Bounds().Min.Y+y))
		}
	}
	return out
}

func rotate180(src image.Image) image.Image {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.Set(w-1-x, h-1-y, src.At(src.Bounds().Min.X+x, src.Bounds().Min.Y+y))
		}
	}
	return out
}

func crop(src image.Image, ox, oy, w, h int) image.Image {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			out.Set(x, y, src.At(src.Bounds().Min.X+ox+x, src.Bounds().Min.Y+oy+y))
		}
	}
	return out
}
