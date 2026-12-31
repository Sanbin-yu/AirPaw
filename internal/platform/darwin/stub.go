//go:build !darwin

// Package darwin is the macOS platform implementation. On other systems
// this stub keeps the project compiling (CI, cross-checks); every call
// fails with a clear message. The real implementation is in darwin.go.
package darwin

import (
	"context"
	"errors"
	"runtime"

	"github.com/Sanbin-yu/AirPaw/internal/frame"
	"github.com/Sanbin-yu/AirPaw/internal/platform"
)

// New returns a stub platform for non-macOS builds.
func New() platform.Platform { return stub{} }

type stub struct{}

var errUnsupported = errors.New("airpaw: platform " + runtime.GOOS + " is not supported yet (macOS first)")

func (stub) Capture(context.Context) (frame.Frame, error) { return frame.Frame{}, errUnsupported }
func (stub) Click(context.Context, float64, float64, platform.Button, int) error {
	return errUnsupported
}
func (stub) Scroll(context.Context, float64, float64, bool, int) error { return errUnsupported }
func (stub) Type(context.Context, string) error                        { return errUnsupported }
func (stub) Hotkey(context.Context, string) error                      { return errUnsupported }
func (stub) OpenApp(context.Context, string) error                     { return errUnsupported }
