//go:build darwin

// Package darwin is the macOS platform implementation.
//
// v0.1 deliberately uses system commands only (screencapture, osascript,
// pbcopy/pbpaste, open) so the whole project stays pure Go with no cgo.
// Known limits of this approach, to be replaced by CGEvent /
// ScreenCaptureKit in v0.2:
//   - right click is emulated with control-click
//   - scroll is emulated with Page Up / Page Down keys (position ignored)
//   - typing goes through the clipboard (saved and restored; non-text
//     clipboard content is lost)
//   - clicks need Accessibility permission for the terminal/app, and
//     screencapture needs Screen Recording permission
package darwin

import (
	"context"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Sanbin-yu/AirPaw/internal/frame"
	"github.com/Sanbin-yu/AirPaw/internal/platform"
)

// New returns the macOS platform.
func New() platform.Platform { return &mac{} }

type mac struct {
	mu       sync.Mutex
	displays []platform.Display
	dispAt   time.Time
}

func run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			return nil, fmt.Errorf("%s: %s", name, strings.TrimSpace(string(ee.Stderr)))
		}
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return out, nil
}

// displayScript enumerates screens via AppKit: one line per screen,
// "x y width height scale" in NSScreen coordinates, main screen
// first. Parsed by platform.ParseNSScreens.
const displayScript = `import AppKit
for screen in NSScreen.screens {
    let f = screen.frame
    print("\(f.origin.x) \(f.origin.y) \(f.size.width) \(f.size.height) \(screen.backingScaleFactor)")
}`

// listDisplays returns all displays, cached briefly: enumeration
// spawns swift, and screens rarely change mid-task.
func (m *mac) listDisplays(ctx context.Context) ([]platform.Display, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.displays != nil && time.Since(m.dispAt) < 15*time.Second {
		return m.displays, nil
	}
	out, err := run(ctx, "swift", "-e", displayScript)
	if err != nil {
		return nil, err
	}
	ds, err := platform.ParseNSScreens(string(out))
	if err != nil {
		return nil, err
	}
	m.displays, m.dispAt = ds, time.Now()
	return ds, nil
}

// targetDisplay picks the screen to capture: the one holding the
// frontmost app's window, so an app opened on an external display is
// what the model sees. Any failure falls back to the main display.
func (m *mac) targetDisplay(ctx context.Context) (platform.Display, bool) {
	ds, err := m.listDisplays(ctx)
	if err != nil || len(ds) == 0 {
		return platform.Display{}, false
	}
	if len(ds) == 1 {
		return ds[0], true
	}
	out, err := run(ctx, "osascript", "-e",
		`tell application "System Events" to tell (first process whose frontmost is true) to get (position of window 1) & (size of window 1)`)
	if err != nil {
		return platform.MainDisplay(ds), true
	}
	x, y, w, h, err := platform.ParseWindowGeometry(string(out))
	if err != nil {
		return platform.MainDisplay(ds), true
	}
	return platform.PickDisplay(ds, x, y, w, h), true
}

func (m *mac) Capture(ctx context.Context) (frame.Frame, error) {
	tmp, err := os.CreateTemp("", "airpaw-*.png")
	if err != nil {
		return frame.Frame{}, err
	}
	path := tmp.Name()
	tmp.Close()
	defer os.Remove(path)
	disp, haveDisp := m.targetDisplay(ctx)
	args := []string{"-x", "-t", "png"}
	if haveDisp {
		args = append(args, "-D", strconv.Itoa(disp.Index))
	}
	args = append(args, path)
	if _, err := run(ctx, "screencapture", args...); err != nil {
		return frame.Frame{}, fmt.Errorf("capture (Screen Recording permission?): %w", err)
	}
	f, err := os.Open(path)
	if err != nil {
		return frame.Frame{}, err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return frame.Frame{}, fmt.Errorf("capture: decode png: %w", err)
	}
	if haveDisp {
		// Derive scale from the actual pixels over the display's
		// logical width; fall back to the reported backing scale.
		scale := disp.Scale
		if disp.Width > 0 {
			if s := float64(img.Bounds().Dx()) / disp.Width; s > 0 {
				scale = s
			}
		}
		return frame.FromImage(img, scale, disp.OriginX, disp.OriginY, 1568, 80)
	}
	// Enumeration unavailable (no swift?): old main-display behavior.
	scale := 1.0
	if out, err := run(ctx, "osascript", "-e",
		`tell application "Finder" to get bounds of window of desktop`); err == nil {
		parts := strings.Split(strings.TrimSpace(string(out)), ",")
		if len(parts) == 4 {
			if lw, err := strconv.ParseFloat(strings.TrimSpace(parts[2]), 64); err == nil && lw > 0 {
				scale = float64(img.Bounds().Dx()) / lw
			}
		}
	}
	return frame.FromImage(img, scale, 0, 0, 1568, 80)
}

func (m *mac) Click(ctx context.Context, x, y float64, btn platform.Button, count int) error {
	verb := "click"
	if count == 2 {
		verb = "double click"
	}
	script := fmt.Sprintf(`tell application "System Events" to %s at {%d, %d}`,
		verb, int(x+0.5), int(y+0.5))
	if btn == platform.Right {
		// System Events has no secondary click; control-click opens the
		// same contextual menu on macOS.
		script = fmt.Sprintf(`tell application "System Events" to click at {%d, %d} using control down`,
			int(x+0.5), int(y+0.5))
	}
	_, err := run(ctx, "osascript", "-e", script)
	if err != nil {
		return fmt.Errorf("click (Accessibility permission?): %w", err)
	}
	return nil
}

func (m *mac) Scroll(ctx context.Context, x, y float64, down bool, amount int) error {
	// No scroll primitive in System Events; Page Down/Up is the v0.1
	// stand-in. Real wheel events arrive with the CGEvent rewrite.
	code := 116 // Page Up
	if down {
		code = 121 // Page Down
	}
	for i := 0; i < amount; i++ {
		if _, err := run(ctx, "osascript", "-e",
			fmt.Sprintf(`tell application "System Events" to key code %d`, code)); err != nil {
			return err
		}
	}
	return nil
}

func (m *mac) Type(ctx context.Context, text string) error {
	saved, _ := run(ctx, "pbpaste")
	defer func() {
		cmd := exec.CommandContext(ctx, "pbcopy")
		cmd.Stdin = strings.NewReader(string(saved))
		_ = cmd.Run()
	}()
	cmd := exec.CommandContext(ctx, "pbcopy")
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("type: pbcopy: %w", err)
	}
	_, err := run(ctx, "osascript", "-e",
		`tell application "System Events" to keystroke "v" using command down`)
	return err
}

var keyCodes = map[string]int{
	"enter": 36, "return": 36, "tab": 48, "space": 49,
	"delete": 51, "backspace": 51, "esc": 53, "escape": 53,
	"left": 123, "right": 124, "down": 125, "up": 126,
	"home": 115, "end": 119, "pageup": 116, "pagedown": 121,
}

var modifierNames = map[string]string{
	"cmd": "command down", "command": "command down",
	"ctrl": "control down", "control": "control down",
	"alt": "option down", "option": "option down",
	"shift": "shift down", "fn": "function down",
}

func (m *mac) Hotkey(ctx context.Context, keys string) error {
	parts := strings.Split(strings.ToLower(keys), "+")
	var mods []string
	for _, p := range parts[:len(parts)-1] {
		mods = append(mods, modifierNames[strings.TrimSpace(p)])
	}
	last := strings.TrimSpace(parts[len(parts)-1])
	using := ""
	if len(mods) > 0 {
		using = " using {" + strings.Join(mods, ", ") + "}"
	}
	var script string
	if code, ok := keyCodes[last]; ok {
		script = fmt.Sprintf(`tell application "System Events" to key code %d%s`, code, using)
	} else {
		script = fmt.Sprintf(`tell application "System Events" to keystroke %q%s`, last, using)
	}
	_, err := run(ctx, "osascript", "-e", script)
	return err
}

func (m *mac) OpenApp(ctx context.Context, name string) error {
	resolved := platform.ResolveAppName(name)
	if _, err := run(ctx, "open", "-a", resolved); err != nil {
		return err
	}
	// open -a alone may leave an already-running app in the background
	// with no window; activate + reopen brings a window forward.
	// Verify it actually came to the front: if it opens on another
	// Space or stays behind, the model sees an unchanged screen and
	// repeats itself.
	for attempt := 0; attempt < 3; attempt++ {
		script := fmt.Sprintf("tell application %q to reopen\ntell application %q to activate", resolved, resolved)
		if _, err := run(ctx, "osascript", "-e", script); err != nil {
			return err
		}
		front, err := run(ctx, "osascript", "-e",
			`tell application "System Events" to get name of first process whose frontmost is true`)
		if err == nil && strings.TrimSpace(string(front)) == resolved {
			return nil
		}
	}
	return fmt.Errorf("open_app: %s did not come to the front", resolved)
}
