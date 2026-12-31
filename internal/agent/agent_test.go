package agent

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Sanbin-yu/AirPaw/internal/action"
	"github.com/Sanbin-yu/AirPaw/internal/executor"
	"github.com/Sanbin-yu/AirPaw/internal/sim"
)

func newAgent(plat *sim.FakePlatform, model *sim.FakeModel, dryRun bool) *Agent {
	return &Agent{
		Platform: plat,
		Model:    model,
		Executor: &executor.Executor{Platform: plat, DryRun: dryRun},
		Confirm:  func(context.Context, string) (bool, error) { return true, nil },
		MaxSteps: 30,
		SleepFunc: func(context.Context, time.Duration) error { return nil },
	}
}

func TestRunCompletes(t *testing.T) {
	plat := &sim.FakePlatform{}
	model := &sim.FakeModel{Script: []action.Action{
		{Kind: action.OpenApp, Name: "Notes"},
		{Kind: action.Click, X: 500, Y: 500},
		{Kind: action.Type, Text: "hello"},
		{Kind: action.Done, Summary: "wrote hello"},
	}}
	res, err := newAgent(plat, model, false).Run(context.Background(), "write hello in Notes")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusDone || res.Steps != 4 {
		t.Errorf("result = %+v, want done in 4 steps", res)
	}
	calls := plat.MachineCalls()
	// Fake screen is 2000x1000px at scale 2, so norm (500,500) is (500,250)pt.
	want := []string{"open_app(Notes)", "click(500,250,btn=0,count=1)", "type(5 chars)"}
	if strings.Join(calls, "|") != strings.Join(want, "|") {
		t.Errorf("machine calls = %v, want %v", calls, want)
	}
}

func TestRunMaxSteps(t *testing.T) {
	plat := &sim.FakePlatform{}
	script := make([]action.Action, 50)
	for i := range script {
		script[i] = action.Action{Kind: action.Click, X: 100 + i*100, Y: 100}
	}
	ag := newAgent(plat, &sim.FakeModel{Script: script}, false)
	ag.MaxSteps = 5
	res, err := ag.Run(context.Background(), "click forever")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusMaxSteps || res.Steps != 5 {
		t.Errorf("result = %+v, want max_steps at 5", res)
	}
	if n := len(plat.MachineCalls()); n != 5 {
		t.Errorf("machine calls = %d, want exactly 5", n)
	}
}

func TestRunAskConfirmDenied(t *testing.T) {
	plat := &sim.FakePlatform{}
	model := &sim.FakeModel{Script: []action.Action{
		{Kind: action.AskConfirm, What: "send the message"},
		{Kind: action.Click, X: 900, Y: 900}, // must never run
	}}
	ag := newAgent(plat, model, false)
	ag.Confirm = func(context.Context, string) (bool, error) { return false, nil }
	res, err := ag.Run(context.Background(), "send it")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusDenied {
		t.Errorf("status = %s, want denied", res.Status)
	}
	if n := len(plat.MachineCalls()); n != 0 {
		t.Errorf("machine calls = %d after denial, want 0", n)
	}
}

func TestRunAskConfirmApproved(t *testing.T) {
	plat := &sim.FakePlatform{}
	model := &sim.FakeModel{Script: []action.Action{
		{Kind: action.AskConfirm, What: "send the message"},
		{Kind: action.Hotkey, Keys: "enter"},
		{Kind: action.Done, Summary: "sent"},
	}}
	res, err := newAgent(plat, model, false).Run(context.Background(), "send it")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusDone {
		t.Errorf("status = %s, want done", res.Status)
	}
	if calls := plat.MachineCalls(); len(calls) != 1 || calls[0] != "hotkey(enter)" {
		t.Errorf("machine calls = %v, want [hotkey(enter)]", calls)
	}
}

func TestRunDryRunTouchesNothing(t *testing.T) {
	plat := &sim.FakePlatform{}
	model := &sim.FakeModel{Script: []action.Action{
		{Kind: action.OpenApp, Name: "Notes"},
		{Kind: action.Click, X: 500, Y: 500},
		{Kind: action.Type, Text: "hello"},
		{Kind: action.Done, Summary: "would have written hello"},
	}}
	res, err := newAgent(plat, model, true).Run(context.Background(), "write hello")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusDone {
		t.Errorf("status = %s, want done", res.Status)
	}
	if n := len(plat.MachineCalls()); n != 0 {
		t.Errorf("dry-run made %d machine calls, want 0: %v", n, plat.MachineCalls())
	}
}

func TestRunAbortedByContext(t *testing.T) {
	plat := &sim.FakePlatform{}
	model := &sim.FakeModel{Script: []action.Action{{Kind: action.Click, X: 1, Y: 1}}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := newAgent(plat, model, false).Run(ctx, "anything")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusAborted {
		t.Errorf("status = %s, want aborted", res.Status)
	}
	if model.Calls != 0 {
		t.Errorf("model called %d times after cancel, want 0", model.Calls)
	}
}

func TestRunStuckOnRepeat(t *testing.T) {
	plat := &sim.FakePlatform{}
	script := make([]action.Action, 10)
	for i := range script {
		script[i] = action.Action{Kind: action.OpenApp, Name: "Notes"}
	}
	res, err := newAgent(plat, &sim.FakeModel{Script: script}, true).Run(context.Background(), "open notes")
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != StatusStuck || res.Steps != 3 {
		t.Errorf("result = %+v, want stuck at 3 steps", res)
	}
}
