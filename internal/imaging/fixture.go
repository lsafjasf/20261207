package imaging

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
)

const (
	FixtureWidth  = 320
	FixtureHeight = 200
)

var (
	PersonalMarkerColor    = color.RGBA{R: 255, G: 59, B: 139, A: 255}
	InternalMarkerColor    = color.RGBA{R: 0, G: 166, B: 166, A: 255}
	PersonalMarkerRect     = image.Rect(20, 30, 100, 70)
	InternalMarkerRect     = image.Rect(200, 120, 290, 170)
	PersonalOnlyMarkerRect = image.Rect(36, 40, 156, 104)
)

func NewSensitiveFixturePNG() ([]byte, error) {
	return NewFixturePNG(true)
}

func NewPersonalOnlyFixturePNG() ([]byte, error) {
	return NewFixturePNG(false)
}

func NewFixturePNG(withInternalMarker bool) ([]byte, error) {
	canvas := image.NewRGBA(image.Rect(0, 0, FixtureWidth, FixtureHeight))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)

	if withInternalMarker {
		draw.Draw(canvas, PersonalMarkerRect, image.NewUniform(PersonalMarkerColor), image.Point{}, draw.Src)
		draw.Draw(canvas, InternalMarkerRect, image.NewUniform(InternalMarkerColor), image.Point{}, draw.Src)
	} else {
		draw.Draw(canvas, PersonalOnlyMarkerRect, image.NewUniform(PersonalMarkerColor), image.Point{}, draw.Src)
	}

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, canvas); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}
