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

func TestParseDisplayProbe(t *testing.T) {
	// Real-machine shape: external 4K is main, laptop below it;
	// front window on the laptop screen (y beyond main height).
	ds, win, err := ParseDisplayProbe(
		"0.0 0.0 1920.0 1080.0 2.0\n222.0 -900.0 1440.0 900.0 2.0\nwin 571.0 1360.0 597.0 385.0\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 2 || win == nil {
		t.Fatalf("displays=%d win=%v", len(ds), win)
	}
	if ds[1].OriginX != 222 || ds[1].OriginY != 1080 {
		t.Errorf("laptop origin = %v,%v want 222,1080", ds[1].OriginX, ds[1].OriginY)
	}
	if got := PickDisplay(ds, win.X, win.Y, win.Width, win.Height); got.Index != 2 {
		t.Errorf("window below main picked display %d, want 2", got.Index)
	}
}

func TestParseDisplayProbeNoWin(t *testing.T) {
	ds, win, err := ParseDisplayProbe("0 0 1512 982 2\n")
	if err != nil || len(ds) != 1 || win != nil {
		t.Errorf("ds=%v win=%v err=%v, want 1 display, nil win", ds, win, err)
	}
	for _, in := range []string{"0 0 1512 982 2\nwin 1 2 3\n", "0 0 1512 982 2\nwin a b c d\n", "win 1 2 3 4\n"} {
		if _, _, err := ParseDisplayProbe(in); err == nil {
			t.Errorf("ParseDisplayProbe(%q) succeeded, want error", in)
		}
	}
}
