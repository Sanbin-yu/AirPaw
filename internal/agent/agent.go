// Package agent is the main loop: screenshot -> model -> action ->
// execute -> fresh screenshot, until done, denied, aborted, or out of
// steps. One action at a time; every decision is based on a screenshot
// taken after the previous action ran.
package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Sanbin-yu/AirPaw/internal/action"
	"github.com/Sanbin-yu/AirPaw/internal/executor"
	"github.com/Sanbin-yu/AirPaw/internal/frame"
	"github.com/Sanbin-yu/AirPaw/internal/logx"
	"github.com/Sanbin-yu/AirPaw/internal/platform"
	"github.com/Sanbin-yu/AirPaw/internal/vision"
)

// Model decides the next action from a screenshot.
type Model interface {
	Decide(ctx context.Context, req vision.Request) (action.Action, error)
}

// Confirmer asks the user to approve a risky step.
type Confirmer func(ctx context.Context, what string) (bool, error)

// Status is how a run ended.
type Status string

const (
	StatusDone     Status = "done"
	StatusMaxSteps Status = "max_steps"
	StatusDenied   Status = "denied"
	StatusAborted  Status = "aborted"
	StatusStuck    Status = "stuck"
)

// Result summarizes a run.
type Result struct {
	Status  Status
	Steps   int
	Summary string
}

// Agent wires the loop together.
type Agent struct {
	Platform  platform.Platform
	Model     Model
	Executor  *executor.Executor
	Confirm   Confirmer
	Logger    *logx.Logger
	MaxSteps  int                                              // default 30
	OnStep    func(step int, desc string)                      // progress callback, may be nil
	OnReply   func(text string)                                // model replies to the user, may be nil
	SleepFunc func(ctx context.Context, d time.Duration) error // tests override
}

// Run executes one task to completion or a stopping condition.
func (a *Agent) Run(ctx context.Context, task string) (Result, error) {
	max := a.MaxSteps
	if max <= 0 {
		max = 30
	}
	var history []string
	lastDesc := ""
	var lastAct action.Action
	repeats := 0
	errors := 0
	for step := 1; step <= max; step++ {
		if err := ctx.Err(); err != nil {
			return Result{Status: StatusAborted, Steps: step - 1}, nil
		}
		start := time.Now()
		fr, err := a.Platform.Capture(ctx)
		if err != nil {
			return Result{Steps: step - 1}, fmt.Errorf("step %d capture: %w", step, err)
		}
		if dir := os.Getenv("AIRPAW_DEBUG_FRAMES"); dir != "" {
			_ = os.MkdirAll(dir, 0o755)
			_ = os.WriteFile(filepath.Join(dir, fmt.Sprintf("step-%02d.jpg", step)), fr.JPEG, 0o644)
		}
		act, err := a.Model.Decide(ctx, vision.Request{
			Task: task, Step: step, Frame: fr, History: history})
		if err != nil {
			if ctx.Err() != nil {
				return Result{Status: StatusAborted, Steps: step - 1}, nil
			}
			return Result{Steps: step - 1}, fmt.Errorf("step %d model: %w", step, err)
		}
		if err := act.Validate(); err != nil {
			return Result{Steps: step - 1}, fmt.Errorf("step %d: %w", step, err)
		}

		desc, done, err := a.dispatch(ctx, act, fr)
		a.Logger.Step(step, act, a.Executor.DryRun, desc, err, time.Since(start))
		if a.OnStep != nil {
			a.OnStep(step, desc)
		}
		if err != nil {
			if ctx.Err() != nil {
				return Result{Status: StatusAborted, Steps: step}, nil
			}
			errors++
			if errors > 3 {
				return Result{Steps: step}, fmt.Errorf("step %d %s: %w", step, act.Kind, err)
			}
			// Feed the failure back: the model can pick another way
			// instead of the run dying on one bad action.
			history = append(history, fmt.Sprintf("step %d: %s FAILED: %v", step, desc, err))
			continue
		}
		history = append(history, fmt.Sprintf("step %d: %s", step, desc))
		if desc == lastDesc || nearRepeat(lastAct, act) {
			repeats++
		} else {
			lastDesc, repeats = desc, 1
		}
		lastAct = act
		if repeats >= 4 && done == nil {
			return Result{Status: StatusStuck, Steps: step,
				Summary: fmt.Sprintf("same action repeated %d times with no progress: %s", repeats, desc)}, nil
		}
		if done != nil {
			done.Steps = step
			return *done, nil
		}
	}
	return Result{Status: StatusMaxSteps, Steps: max,
		Summary: fmt.Sprintf("stopped after %d steps", max)}, nil
}

// dispatch handles one action; a non-nil Result ends the run.
func (a *Agent) dispatch(ctx context.Context, act action.Action, fr frame.Frame) (string, *Result, error) {
	switch act.Kind {
	case action.Done:
		return "done: " + act.Summary, &Result{Status: StatusDone, Summary: act.Summary}, nil
	case action.Reply:
		if a.OnReply != nil {
			a.OnReply(act.Text)
		}
		if act.Finished {
			return "reply (finished)", &Result{Status: StatusDone, Summary: act.Text}, nil
		}
		return "reply", nil, nil
	case action.AskConfirm:
		if a.Confirm == nil {
			return "ask_confirm denied (no confirmer)", &Result{Status: StatusDenied, Summary: act.What}, nil
		}
		ok, err := a.Confirm(ctx, act.What)
		if err != nil {
			return "ask_confirm error", nil, err
		}
		if !ok {
			return "ask_confirm denied by user", &Result{Status: StatusDenied, Summary: act.What}, nil
		}
		return "ask_confirm approved: " + act.What, nil, nil
	case action.Wait:
		if a.Executor.DryRun || act.Seconds == 0 {
			return fmt.Sprintf("wait %ds", act.Seconds), nil, nil
		}
		sleep := a.SleepFunc
		if sleep == nil {
			sleep = sleepCtx
		}
		if err := sleep(ctx, time.Duration(act.Seconds)*time.Second); err != nil {
			return "wait interrupted", nil, err
		}
		return fmt.Sprintf("waited %ds", act.Seconds), nil, nil
	default:
		desc, err := a.Executor.Execute(ctx, act, fr)
		if err == nil && !a.Executor.DryRun {
			// Let the UI settle so the next screenshot shows the result,
			// not the animation halfway there.
			settle := 400 * time.Millisecond
			if act.Kind == action.OpenApp {
				settle = 1200 * time.Millisecond
			}
			sleep := a.SleepFunc
			if sleep == nil {
				sleep = sleepCtx
			}
			_ = sleep(ctx, settle)
		}
		return desc, nil, err
	}
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// nearRepeat reports whether two actions are effectively the same
// attempt: same kind, and for clicks/scrolls within 15 normalized
// units. Models stuck on a target jitter a few units each step, which
// exact-description matching misses.
func nearRepeat(a, b action.Action) bool {
	if a.Kind == "" || a.Kind != b.Kind {
		return false
	}
	switch a.Kind {
	case action.Click, action.DoubleClick, action.RightClick, action.Scroll:
		dx, dy := a.X-b.X, a.Y-b.Y
		if dx < 0 {
			dx = -dx
		}
		if dy < 0 {
			dy = -dy
		}
		return dx <= 15 && dy <= 15
	}
	return false
}
