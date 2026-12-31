package platform

import "testing"

func TestParseNSScreensSingle(t *testing.T) {
	ds, err := ParseNSScreens("0 0 1512 982 2\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 {
		t.Fatalf("got %d displays, want 1", len(ds))
	}
	d := ds[0]
	if d.Index != 1 || !d.Main || d.OriginX != 0 || d.OriginY != 0 ||
		d.Width != 1512 || d.Height != 982 || d.Scale != 2 {
		t.Errorf("single display = %+v", d)
	}
}

func TestParseNSScreensExternalRight(t *testing.T) {
	// Main 1512x982 Retina; external 1920x1080 scale 1 to its right,
	// bottoms aligned (NSScreen y=0 for both).
	ds, err := ParseNSScreens("0 0 1512 982 2\n1512 0 1920 1080 1\n")
	if err != nil {
		t.Fatal(err)
	}
	ext := ds[1]
	if ext.Index != 2 || ext.Main || ext.Scale != 1 {
		t.Errorf("external = %+v", ext)
	}
	if ext.OriginX != 1512 {
		t.Errorf("external OriginX = %v, want 1512", ext.OriginX)
	}
	// Taller than main and bottom-aligned: its top sits above the
	// main screen's top, so top-left origin y is negative.
	if ext.OriginY != 982-1080 {
		t.Errorf("external OriginY = %v, want %v", ext.OriginY, 982-1080)
	}
}

func TestParseNSScreensExternalLeftNegativeOrigin(t *testing.T) {
	// External on the left: NSScreen x is negative there, and the
	// click space keeps that negative origin.
	ds, err := ParseNSScreens("0 0 1512 982 2\n-1920 0 1920 1080 1\n")
	if err != nil {
		t.Fatal(err)
	}
	if ds[1].OriginX != -1920 {
		t.Errorf("left external OriginX = %v, want -1920", ds[1].OriginX)
	}
	// A window centered on the left screen picks display 2.
	got := PickDisplay(ds, -1500, 100, 800, 600)
	if got.Index != 2 {
		t.Errorf("PickDisplay left window = index %d, want 2", got.Index)
	}
	// A window on the main screen picks display 1.
	got = PickDisplay(ds, 100, 100, 800, 600)
	if got.Index != 1 {
		t.Errorf("PickDisplay main window = index %d, want 1", got.Index)
	}
}

func TestParseNSScreensBad(t *testing.T) {
	for _, in := range []string{"", "0 0 1512\n", "a b c d e\n", "0 0 0 982 2\n"} {
		if _, err := ParseNSScreens(in); err == nil {
			t.Errorf("ParseNSScreens(%q) succeeded, want error", in)
		}
	}
}

func TestPickDisplayStraddlingAndOffscreen(t *testing.T) {
	ds, _ := ParseNSScreens("0 0 1512 982 2\n1512 0 1920 1080 1\n")
	// Center on external even though it straddles the boundary.
	if got := PickDisplay(ds, 1400, 100, 800, 600); got.Index != 2 {
		t.Errorf("straddling window picked %d, want 2", got.Index)
	}
	// Completely offscreen: fall back to main.
	if got := PickDisplay(ds, 9000, 9000, 100, 100); got.Index != 1 {
		t.Errorf("offscreen window picked %d, want main (1)", got.Index)
	}
}

func TestParseWindowGeometry(t *testing.T) {
	x, y, w, h, err := ParseWindowGeometry("-1800, 40, 900, 700")
	if err != nil {
		t.Fatal(err)
	}
	if x != -1800 || y != 40 || w != 900 || h != 700 {
		t.Errorf("geometry = %v %v %v %v", x, y, w, h)
	}
	if _, _, _, _, err := ParseWindowGeometry("nope"); err == nil {
		t.Error("bad geometry accepted")
	}
}
