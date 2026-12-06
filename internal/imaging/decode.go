package imaging

import (
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
)

// DecodedImage bundles the encoded bytes, their format and the decoded pixels.
type DecodedImage struct {
	Raw    []byte
	Format string
	Image  image.Image
}

// Decode reads a PNG or JPEG image and keeps the original bytes so the exact
// content hash can still be computed after decoding.
func Decode(raw []byte) (*DecodedImage, error) {
	img, format, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return &DecodedImage{Raw: raw, Format: format, Image: img}, nil
}

// Encode re-encodes pixels in the requested format ("png" or "jpeg"). It is
// used by the mock sample generator to produce re-encoded versions.
func Encode(img image.Image, format string, quality int) ([]byte, error) {
	var buf bytes.Buffer
	switch format {
	case "png":
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
	case "jpeg", "jpg":
		opts := &jpeg.Options{Quality: quality}
		if quality <= 0 {
			opts.Quality = jpeg.DefaultQuality
		}
		if err := jpeg.Encode(&buf, img, opts); err != nil {
			return nil, err
		}
	default:
		return nil, &UnsupportedFormatError{Format: format}
	}
	return buf.Bytes(), nil
}

// UnsupportedFormatError marks an image format the service cannot encode.
type UnsupportedFormatError struct{ Format string }

func (e *UnsupportedFormatError) Error() string {
	return "unsupported image format: " + e.Format
}

// Width returns the image width in pixels.
func Width(img image.Image) int { return img.Bounds().Dx() }

// Height returns the image height in pixels.
func Height(img image.Image) int { return img.Bounds().Dy() }
