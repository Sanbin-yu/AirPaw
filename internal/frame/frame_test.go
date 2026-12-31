package frame

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func TestToPoint(t *testing.T) {
	tests := []struct {
		name         string
		f            Frame
		nx, ny       int
		wantX, wantY float64
	}{
		{"retina center", Frame{WidthPx: 3024, HeightPx: 1964, Scale: 2}, 500, 500, 756, 491},
		{"retina top-left", Frame{WidthPx: 3024, HeightPx: 1964, Scale: 2}, 0, 0, 0, 0},
		{"retina bottom-right", Frame{WidthPx: 3024, HeightPx: 1964, Scale: 2}, 1000, 1000, 1512, 982},
		{"scale1 center", Frame{WidthPx: 1920, HeightPx: 1080, Scale: 1}, 500, 500, 960, 540},
		{"quarter", Frame{WidthPx: 2000, HeightPx: 1000, Scale: 2}, 250, 750, 250, 375},
		{"origin offset second display", Frame{WidthPx: 2000, HeightPx: 1000, Scale: 2, OriginX: 1512, OriginY: -100}, 500, 500, 2012, 150},
		{"fractional scale", Frame{WidthPx: 3000, HeightPx: 2000, Scale: 1.5}, 100, 100, 200, 133.333},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			x, y := tc.f.ToPoint(tc.nx, tc.ny)
			if math.Abs(x-tc.wantX) > 0.01 || math.Abs(y-tc.wantY) > 0.01 {
				t.Errorf("ToPoint(%d,%d) = (%.2f,%.2f), want (%.2f,%.2f)",
					tc.nx, tc.ny, x, y, tc.wantX, tc.wantY)
			}
		})
	}
}

func TestFromImageDownscaleKeepsGeometry(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3024, 1964))
	for y := 0; y < 1964; y += 7 {
		for x := 0; x < 3024; x += 7 {
			img.Set(x, y, color.RGBA{R: uint8(x % 256), G: uint8(y % 256), B: 128, A: 255})
		}
	}
	f, err := FromImage(img, 2, 0, 0, 1568, 80)
	if err != nil {
		t.Fatal(err)
	}
	if f.WidthPx != 3024 || f.HeightPx != 1964 || f.Scale != 2 {
		t.Errorf("geometry = %dx%d scale %v, want original capture geometry", f.WidthPx, f.HeightPx, f.Scale)
	}
	if len(f.JPEG) == 0 {
		t.Error("empty JPEG")
	}
	// Center must still map to the logical center after downscaling.
	x, y := f.ToPoint(500, 500)
	if x != 756 || y != 491 {
		t.Errorf("center = (%.0f,%.0f), want (756,491)", x, y)
	}
}

func TestFromImageRejectsBadScale(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 10, 10))
	if _, err := FromImage(img, 0, 0, 0, 1568, 80); err == nil {
		t.Error("scale 0 should error")
	}
}
