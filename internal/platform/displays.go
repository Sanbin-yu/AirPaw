package platform

import (
	"fmt"
	"strconv"
	"strings"
)

// Display is one screen's geometry in logical points, with the origin
// at its top-left corner in the global coordinate space the OS clicks
// in. Index is the 1-based display number screencapture -D expects
// (1 = main display).
type Display struct {
	Index   int
	OriginX float64
	OriginY float64
	Width   float64
	Height  float64
	Scale   float64 // pixels per logical point (2 on Retina)
	Main    bool
}

// ParseNSScreens parses the output of the display enumeration script:
// one line per screen, "x y width height scale", in NSScreen
// coordinates (origin at the main screen's bottom-left, y growing
// up). The first line is the main display. Returned displays use
// top-left origins in the global click space, so a screen arranged
// left of the main one gets a negative OriginX.
func ParseNSScreens(out string) ([]Display, error) {
	var raw []Display
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 5 {
			return nil, fmt.Errorf("displays: bad line %q", line)
		}
		var v [5]float64
		for i, s := range f {
			n, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return nil, fmt.Errorf("displays: bad number %q", s)
			}
			v[i] = n
		}
		if v[2] <= 0 || v[3] <= 0 || v[4] <= 0 {
			return nil, fmt.Errorf("displays: bad geometry in %q", line)
		}
		raw = append(raw, Display{OriginX: v[0], OriginY: v[1],
			Width: v[2], Height: v[3], Scale: v[4]})
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("displays: no screens")
	}
	mainH := raw[0].Height
	for i := range raw {
		raw[i].Index = i + 1
		raw[i].Main = i == 0
		// Flip y: NSScreen measures from the main screen's bottom
		// edge upward; the click space measures from its top edge
		// downward.
		raw[i].OriginY = mainH - (raw[i].OriginY + raw[i].Height)
	}
	return raw, nil
}

// MainDisplay returns the main display, or the first if none is
// flagged.
func MainDisplay(ds []Display) Display {
	for _, d := range ds {
		if d.Main {
			return d
		}
	}
	return ds[0]
}

// PickDisplay chooses the display a window belongs to: the one
// containing the window's center, else the one it overlaps most,
// else the main display. Window geometry is in logical points with a
// top-left origin, as System Events reports it.
func PickDisplay(ds []Display, wx, wy, ww, wh float64) Display {
	cx, cy := wx+ww/2, wy+wh/2
	for _, d := range ds {
		if cx >= d.OriginX && cx < d.OriginX+d.Width &&
			cy >= d.OriginY && cy < d.OriginY+d.Height {
			return d
		}
	}
	best, bestArea := MainDisplay(ds), 0.0
	for _, d := range ds {
		ox := min(wx+ww, d.OriginX+d.Width) - max(wx, d.OriginX)
		oy := min(wy+wh, d.OriginY+d.Height) - max(wy, d.OriginY)
		if ox > 0 && oy > 0 && ox*oy > bestArea {
			best, bestArea = d, ox*oy
		}
	}
	return best
}

// ParseWindowGeometry parses System Events window position+size
// output: "x, y, width, height" in logical points, top-left origin.
func ParseWindowGeometry(out string) (x, y, w, h float64, err error) {
	parts := strings.Split(strings.TrimSpace(out), ",")
	if len(parts) != 4 {
		return 0, 0, 0, 0, fmt.Errorf("window geometry: bad output %q", out)
	}
	v := make([]float64, 4)
	for i, p := range parts {
		n, e := strconv.ParseFloat(strings.TrimSpace(p), 64)
		if e != nil {
			return 0, 0, 0, 0, fmt.Errorf("window geometry: bad number %q", p)
		}
		v[i] = n
	}
	return v[0], v[1], v[2], v[3], nil
}
