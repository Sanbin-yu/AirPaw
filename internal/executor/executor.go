// Package executor carries out one validated action on the platform.
// In dry-run mode it reports what would happen and touches nothing.
package executor

import (
	"context"
	"fmt"

	"github.com/Sanbin-yu/AirPaw/internal/action"
	"github.com/Sanbin-yu/AirPaw/internal/frame"
	"github.com/Sanbin-yu/AirPaw/internal/platform"
)

// Executor runs actions; DryRun=true means print-only.
type Executor struct {
	Platform platform.Platform
	DryRun   bool
}

// Execute performs one machine action (click/scroll/type/hotkey/open_app)
// and returns a one-line description of what happened. Control actions
// (wait/ask_confirm/reply/done) are the agent's job, not the executor's.
func (e *Executor) Execute(ctx context.Context, a action.Action, f frame.Frame) (string, error) {
	x, y := f.ToPoint(a.X, a.Y)
	desc := describe(a, x, y)
	if e.DryRun {
		return "dry-run: would " + desc, nil
	}
	var err error
	switch a.Kind {
	case action.Click:
		err = e.Platform.Click(ctx, x, y, platform.Left, 1)
	case action.DoubleClick:
		err = e.Platform.Click(ctx, x, y, platform.Left, 2)
	case action.RightClick:
		err = e.Platform.Click(ctx, x, y, platform.Right, 1)
	case action.Scroll:
		err = e.Platform.Scroll(ctx, x, y, a.Direction == "down", a.Amount)
	case action.Type:
		err = e.Platform.Type(ctx, a.Text)
	case action.Hotkey:
		err = e.Platform.Hotkey(ctx, a.Keys)
	case action.OpenApp:
		err = e.Platform.OpenApp(ctx, a.Name)
	default:
		return "", fmt.Errorf("executor: %s is not a machine action", a.Kind)
	}
	if err != nil {
		return "", err
	}
	return desc, nil
}

func describe(a action.Action, x, y float64) string {
	switch a.Kind {
	case action.Click, action.DoubleClick, action.RightClick:
		return fmt.Sprintf("%s at (%.0f, %.0f)pt [norm %d,%d]", a.Kind, x, y, a.X, a.Y)
	case action.Scroll:
		return fmt.Sprintf("scroll %s x%d at (%.0f, %.0f)pt", a.Direction, a.Amount, x, y)
	case action.Type:
		return fmt.Sprintf("type %d chars", len([]rune(a.Text)))
	case action.Hotkey:
		return "hotkey " + a.Keys
	case action.OpenApp:
		return "open app " + a.Name
	default:
		return string(a.Kind)
	}
}
