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
	"time"
	"sync"

	"github.com/Sanbin-yu/AirPaw/internal/frame"
	"github.com/Sanbin-yu/AirPaw/internal/platform"
)

// New returns the macOS platform.
func New() platform.Platform { return &mac{} }

type mac struct {
	mu         sync.Mutex
	scriptPath string // probe script temp file, written once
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

// probeScript enumerates screens and the frontmost normal window
// in one run. Screen lines: "x y width height scale" in NSScreen
// coordinates, main first. Final line, when a window is readable:
// "win x y width height" in top-left click coordinates (the first
// layer-0 window; higher layers are Window Server chrome).
// Parsed by platform.ParseDisplayProbe.
//
// It must run from a file: `swift -e` crashes in the lldb REPL on
// some machines, `swift <file>` does not. Reading the window via
// CGWindowList also avoids System Events, whose window access is
// refused (-1719) without extra Accessibility grants.
const probeScript = `import AppKit
import CoreGraphics
for screen in NSScreen.screens {
    let f = screen.frame
    print("\(f.origin.x) \(f.origin.y) \(f.size.width) \(f.size.height) \(screen.backingScaleFactor)")
}
if let list = CGWindowListCopyWindowInfo([.optionOnScreenOnly, .excludeDesktopElements], kCGNullWindowID) as? [[String: Any]] {
    for w in list {
        guard (w[kCGWindowLayer as String] as? Int) == 0,
              let b = w[kCGWindowBounds as String] as? [String: Any],
              let x = b["X"] as? NSNumber, let y = b["Y"] as? NSNumber,
              let width = b["Width"] as? NSNumber, let height = b["Height"] as? NSNumber
        else { continue }
        print("win \(x.doubleValue) \(y.doubleValue) \(width.doubleValue) \(height.doubleValue)")
        break
    }
}
`

// probe runs the script and returns displays plus the frontmost
// window. It runs on every Capture (~0.2s measured): the window
// position must be fresh each step, and screens come with it.
func (m *mac) probe(ctx context.Context) ([]platform.Display, *platform.Window, error) {
	m.mu.Lock()
	if m.scriptPath == "" {
		f, err := os.CreateTemp("", "airpaw-probe-*.swift")
		if err != nil {
			m.mu.Unlock()
			return nil, nil, err
		}
		if _, err := f.WriteString(probeScript); err != nil {
			f.Close()
			m.mu.Unlock()
			return nil, nil, err
		}
		f.Close()
		m.scriptPath = f.Name()
	}
	path := m.scriptPath
	m.mu.Unlock()
	out, err := run(ctx, "swift", path)
	if err != nil {
		return nil, nil, err
	}
	return platform.ParseDisplayProbe(string(out))
}

// targetDisplay picks the screen to capture: the one holding the
// frontmost window, so an app opened on an external display is
// what the model sees. Any failure falls back to the main display.
func (m *mac) targetDisplay(ctx context.Context) (platform.Display, bool) {
	ds, win, err := m.probe(ctx)
	if err != nil || len(ds) == 0 {
		return platform.Display{}, false
	}
	if len(ds) == 1 || win == nil {
		return platform.MainDisplay(ds), true
	}
	return platform.PickDisplay(ds, win.X, win.Y, win.Width, win.Height), true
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
		return frame.FromImage(img, scale, disp.OriginX, disp.OriginY, 2048, 85)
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
	return frame.FromImage(img, scale, 0, 0, 2048, 85)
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
		script = fmt.Sprintf(`tell application "System Events"
	key down control
	click at {%d, %d}
	key up control
end tell`, int(x+0.5), int(y+0.5))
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
	// Verify the clipboard really holds our text before pasting, and
	// give the app time to read it before the deferred restore runs:
	// restoring too early pastes whatever the user had copied before.
	for i := 0; i < 10; i++ {
		if got, err := run(ctx, "pbpaste"); err == nil && string(got) == text {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	_, err := run(ctx, "osascript", "-e",
		`tell application "System Events" to keystroke "v" using command down`)
	if err == nil {
		time.Sleep(300 * time.Millisecond)
	}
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
