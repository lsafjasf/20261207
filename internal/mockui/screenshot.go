package mockui

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"

	"rendercheck/internal/rendercheck"
)

func ScreenshotPNG(device rendercheck.Device, component string) ([]byte, error) {
	width, height := 960, 620
	if device.Platform == "mobile" {
		width, height = 480, 760
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(canvas, canvas.Bounds(), &image.Uniform{color.RGBA{247, 245, 240, 255}}, image.Point{}, draw.Src)

	header := color.RGBA{25, 32, 38, 255}
	fillRect(canvas, image.Rect(24, 24, width-24, 92), header)
	fillRect(canvas, image.Rect(42, 48, width/2, 68), color.RGBA{235, 235, 230, 255})

	blocks := map[string]image.Rectangle{
		"hero-banner":  image.Rect(24, 112, width-24, 250),
		"product-grid": image.Rect(24, 270, width-24, height-110),
		"footer":       image.Rect(24, height-90, width-24, height-24),
	}
	colors := map[string]color.RGBA{
		"hero-banner":  {232, 94, 58, 255},
		"product-grid": {46, 125, 108, 255},
		"footer":       {68, 72, 96, 255},
	}
	for id, rectangle := range blocks {
		fill := colors[id]
		fillRect(canvas, rectangle, color.RGBA{fill.R, fill.G, fill.B, 72})
		drawBorder(canvas, rectangle, fill, 2)
	}
	if rectangle, ok := blocks[component]; ok {
		drawBorder(canvas, rectangle, color.RGBA{190, 30, 45, 255}, 6)
		marker := image.Rect(rectangle.Min.X+12, rectangle.Min.Y+12, rectangle.Min.X+38, rectangle.Min.Y+38)
		fillRect(canvas, marker, color.RGBA{190, 30, 45, 255})
	}

	var output bytes.Buffer
	if err := png.Encode(&output, canvas); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}

func fillRect(target *image.RGBA, rectangle image.Rectangle, fill color.Color) {
	draw.Draw(target, rectangle, &image.Uniform{fill}, image.Point{}, draw.Src)
}

func drawBorder(target *image.RGBA, rectangle image.Rectangle, fill color.Color, thickness int) {
	fillRect(target, image.Rect(rectangle.Min.X, rectangle.Min.Y, rectangle.Max.X, rectangle.Min.Y+thickness), fill)
	fillRect(target, image.Rect(rectangle.Min.X, rectangle.Max.Y-thickness, rectangle.Max.X, rectangle.Max.Y), fill)
	fillRect(target, image.Rect(rectangle.Min.X, rectangle.Min.Y, rectangle.Min.X+thickness, rectangle.Max.Y), fill)
	fillRect(target, image.Rect(rectangle.Max.X-thickness, rectangle.Min.Y, rectangle.Max.X, rectangle.Max.Y), fill)
}
