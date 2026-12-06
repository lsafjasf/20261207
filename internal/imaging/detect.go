package imaging

import "image"

// VerifyThreshold is the minimum sampled pixel similarity required to accept a
// candidate geometric transform.
const VerifyThreshold = 0.90

const verifySamples = 4096

// Detect determines how dst was derived from src. When no supported transform
// reproduces the new pixels it returns KindUnknown; callers must then
// invalidate every mapped region rather than guessing.
func Detect(src, dst image.Image) Transform {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	base := Transform{SrcWidth: sw, SrcHeight: sh, DstWidth: dw, DstHeight: dh}

	if sw == dw && sh == dh {
		if EqualImages(src, dst) {
			base.Kind = KindNone
			return base
		}
		if PixelSimilarity(src, dst, verifySamples) >= VerifyThreshold {
			base.Kind = KindReencode
			return base
		}
		for _, rot := range []struct {
			kind     Kind
			rotation int
		}{
			{KindRotate90, 90}, {KindRotate180, 180}, {KindRotate270, 270},
		} {
			if rotated := rotate(src, rot.rotation); rotated != nil &&
				PixelSimilarity(rotated, dst, verifySamples) >= VerifyThreshold {
				base.Kind = rot.kind
				base.Rotation = rot.rotation
				return base
			}
		}
	}

	if sw != dw || sh != dh {
		for _, rot := range []struct {
			kind     Kind
			rotation int
		}{
			{KindRotate90, 90}, {KindRotate270, 270},
		} {
			rotated := rotate(src, rot.rotation)
			if rotated == nil || rotated.Bounds().Dx() != dw || rotated.Bounds().Dy() != dh {
				continue
			}
			if PixelSimilarity(rotated, dst, verifySamples) >= VerifyThreshold {
				base.Kind = rot.kind
				base.Rotation = rot.rotation
				return base
			}
		}

		if dw <= sw && dh <= sh {
			if crop, ok := detectCrop(src, dst, base); ok {
				return crop
			}
		}
		if scaled, ok := detectScale(src, dst, base); ok {
			return scaled
		}
	}

	base.Kind = KindUnknown
	return base
}

func detectScale(src, dst image.Image, base Transform) (Transform, bool) {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	sx, sy := float64(dw)/float64(sw), float64(dh)/float64(sh)
	rebuilt := resizeNearest(src, dw, dh)
	if PixelSimilarity(rebuilt, dst, verifySamples) < VerifyThreshold {
		return Transform{}, false
	}
	base.Kind = KindScale
	base.ScaleX, base.ScaleY = sx, sy
	return base, true
}

func detectCrop(src, dst image.Image, base Transform) (Transform, bool) {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	stepX, stepY := 1, 1
	if sw*sh > 120*120 {
		stepX, stepY = 4, 4
	}
	for oy := 0; oy+dh <= sh; oy += stepY {
		for ox := 0; ox+dw <= sw; ox += stepX {
			if cropMatches(src, dst, ox, oy) {
				base.Kind = KindCrop
				base.CropX, base.CropY = ox, oy
				return base, true
			}
		}
	}
	return Transform{}, false
}

func cropMatches(src, dst image.Image, offsetX, offsetY int) bool {
	sb, db := src.Bounds(), dst.Bounds()
	dw, dh := db.Dx(), db.Dy()
	step := 1
	if dw*dh > verifySamples {
		step = (dw * dh) / verifySamples
	}
	match, count := 0, 0
	for i := 0; i < dw*dh; i += step {
		x, y := i%dw, i/dw
		sp := src.At(sb.Min.X+offsetX+x, sb.Min.Y+offsetY+y)
		dp := dst.At(db.Min.X+x, db.Min.Y+y)
		sr, sg, sb1, sa := sp.RGBA()
		dr, dg, db1, da := dp.RGBA()
		count++
		if closeChannel(sr, dr, channelTolerance) && closeChannel(sg, dg, channelTolerance) &&
			closeChannel(sb1, db1, channelTolerance) && closeChannel(sa, da, channelTolerance) {
			match++
		}
	}
	return count > 0 && float64(match)/float64(count) >= VerifyThreshold
}

func rotate(src image.Image, degrees int) image.Image {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	switch degrees {
	case 90, 270:
		dst := image.NewRGBA(image.Rect(0, 0, sh, sw))
		for y := 0; y < sh; y++ {
			for x := 0; x < sw; x++ {
				var nx, ny int
				switch degrees {
				case 90:
					nx, ny = sh-1-y, x
				case 270:
					nx, ny = y, sw-1-x
				}
				dst.Set(nx, ny, src.At(src.Bounds().Min.X+x, src.Bounds().Min.Y+y))
			}
		}
		return dst
	case 180:
		dst := image.NewRGBA(image.Rect(0, 0, sw, sh))
		for y := 0; y < sh; y++ {
			for x := 0; x < sw; x++ {
				dst.Set(sw-1-x, sh-1-y, src.At(src.Bounds().Min.X+x, src.Bounds().Min.Y+y))
			}
		}
		return dst
	default:
		return nil
	}
}

func resizeNearest(src image.Image, dw, dh int) image.Image {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			sx := clampInt(int(float64(x)*float64(sw)/float64(dw)), 0, sw-1)
			sy := clampInt(int(float64(y)*float64(sh)/float64(dh)), 0, sh-1)
			dst.Set(x, y, src.At(src.Bounds().Min.X+sx, src.Bounds().Min.Y+sy))
		}
	}
	return dst
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
