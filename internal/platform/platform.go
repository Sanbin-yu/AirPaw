// Package platform isolates everything OS-specific behind one interface.
// v0.1 ships a macOS implementation (internal/platform/darwin) built on
// system commands; Windows comes later without touching the core.
package platform

import (
	"context"

	"github.com/Sanbin-yu/AirPaw/internal/frame"
)

// Button is a mouse button.
type Button int

const (
	Left Button = iota
	Right
)

// Platform is what the executor needs from the operating system.
// Coordinates are logical points (see frame.Frame.ToPoint).
type Platform interface {
	// Capture grabs the main display as a model-ready frame.
	Capture(ctx context.Context) (frame.Frame, error)
	// Click clicks count times (1 or 2) at a point.
	Click(ctx context.Context, x, y float64, btn Button, count int) error
	// Scroll scrolls amount notches at a point; down=true scrolls down.
	Scroll(ctx context.Context, x, y float64, down bool, amount int) error
	// Type enters Unicode text into the focused field.
	Type(ctx context.Context, text string) error
	// Hotkey presses a combination like "cmd+shift+s".
	Hotkey(ctx context.Context, keys string) error
	// OpenApp opens an application by name.
	OpenApp(ctx context.Context, name string) error
}
