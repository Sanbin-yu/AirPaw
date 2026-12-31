// Package frame holds one screenshot and the coordinate conversions
// between the three spaces AirPaw deals with:
//
//	normalized 0-1000 (what the model reports)
//	screenshot pixels (what was captured, Retina-scaled)
//	logical points    (what the OS clicks in)
package frame

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
)

// Frame is one screenshot ready to send to the model, plus the geometry
// needed to turn model coordinates back into clicks.
type Frame struct {
	JPEG     []byte  // compressed image sent to the model
	WidthPx  int     // captured width in pixels (before resize)
	HeightPx int     // captured height in pixels (before resize)
	Scale    float64 // pixels per logical point (2 on Retina)
	OriginX  float64 // display origin in logical points
	OriginY  float64
}

// LogicalSize returns the display size in points.
func (f Frame) LogicalSize() (w, h float64) {
	return float64(f.WidthPx) / f.Scale, float64(f.HeightPx) / f.Scale
}

// ToPoint converts normalized 0-1000 model coordinates to logical points
// the OS can click. Callers must have validated the range (action does).
func (f Frame) ToPoint(nx, ny int) (x, y float64) {
	px := float64(nx) / 1000 * float64(f.WidthPx)
	py := float64(ny) / 1000 * float64(f.HeightPx)
	return f.OriginX + px/f.Scale, f.OriginY + py/f.Scale
}

// FromImage compresses a captured image for the model: downscale so the
// long edge is at most maxLong pixels, then JPEG-encode. Geometry fields
// keep the original capture size so ToPoint stays exact.
func FromImage(img image.Image, scale, originX, originY float64, maxLong, quality int) (Frame, error) {
	if scale <= 0 {
		return Frame{}, fmt.Errorf("frame: scale must be positive, got %v", scale)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return Frame{}, fmt.Errorf("frame: empty image")
	}
	out := img
	if maxLong > 0 && (w > maxLong || h > maxLong) {
		nw, nh := w, h
		if w >= h {
			nw, nh = maxLong, h*maxLong/w
		} else {
			nw, nh = w*maxLong/h, maxLong
		}
		if nh < 1 {
			nh = 1
		}
		if nw < 1 {
			nw = 1
		}
		out = resizeBilinear(img, nw, nh)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, out, &jpeg.Options{Quality: quality}); err != nil {
		return Frame{}, fmt.Errorf("frame: encode jpeg: %w", err)
	}
	return Frame{JPEG: buf.Bytes(), WidthPx: w, HeightPx: h,
		Scale: scale, OriginX: originX, OriginY: originY}, nil
}

// resizeBilinear is a small stdlib-only downscaler; good enough for
// screenshots sent to a model. Swap for a better filter if small text
// turns out unreadable in real use.
func resizeBilinear(src image.Image, nw, nh int) image.Image {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		fy := (float64(y)+0.5)*float64(sh)/float64(nh) - 0.5
		y0 := int(fy)
		if y0 < 0 {
			y0, fy = 0, 0
		}
		if y0 > sh-2 {
			y0 = sh - 2
		}
		if sh == 1 {
			y0 = 0
		}
		ty := fy - float64(y0)
		if ty < 0 {
			ty = 0
		}
		if ty > 1 {
			ty = 1
		}
		for x := 0; x < nw; x++ {
			fx := (float64(x)+0.5)*float64(sw)/float64(nw) - 0.5
			x0 := int(fx)
			if x0 < 0 {
				x0, fx = 0, 0
			}
			if x0 > sw-2 {
				x0 = sw - 2
			}
			if sw == 1 {
				x0 = 0
			}
			tx := fx - float64(x0)
			if tx < 0 {
				tx = 0
			}
			if tx > 1 {
				tx = 1
			}
			dst.Set(x, y, bilinear(src, sb.Min.X+x0, sb.Min.Y+y0, tx, ty, sw, sh))
		}
	}
	return dst
}

func bilinear(src image.Image, x0, y0 int, tx, ty float64, sw, sh int) color.Color {
	x1, y1 := x0+1, y0+1
	if x1 >= src.Bounds().Min.X+sw {
		x1 = x0
	}
	if y1 >= src.Bounds().Min.Y+sh {
		y1 = y0
	}
	c00 := rgba(src.At(x0, y0))
	c10 := rgba(src.At(x1, y0))
	c01 := rgba(src.At(x0, y1))
	c11 := rgba(src.At(x1, y1))
	mix := func(a, b, c, d float64) uint8 {
		v := a*(1-tx)*(1-ty) + b*tx*(1-ty) + c*(1-tx)*ty + d*tx*ty
		return uint8(v + 0.5)
	}
	return color.RGBA{
		R: mix(c00[0], c10[0], c01[0], c11[0]),
		G: mix(c00[1], c10[1], c01[1], c11[1]),
		B: mix(c00[2], c10[2], c01[2], c11[2]),
		A: 255,
	}
}

func rgba(c color.Color) [3]float64 {
	r, g, b, _ := c.RGBA()
	return [3]float64{float64(r >> 8), float64(g >> 8), float64(b >> 8)}
}
