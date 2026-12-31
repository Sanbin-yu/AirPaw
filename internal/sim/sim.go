// Package sim provides a fake platform and a scripted fake model so the
// agent loop's safety rules can be tested without a real screen, a real
// model, or any network. Inspired by SayHand's sim.rs.
package sim

import (
	"context"
	"errors"
	"fmt"

	"github.com/Sanbin-yu/AirPaw/internal/action"
	"github.com/Sanbin-yu/AirPaw/internal/frame"
	"github.com/Sanbin-yu/AirPaw/internal/platform"
	"github.com/Sanbin-yu/AirPaw/internal/vision"
)

// FakePlatform records every call instead of touching a real machine.
// Its screen is 2000x1000 px at scale 2 (1000x500 logical points).
type FakePlatform struct {
	Calls []string
}

func (p *FakePlatform) Capture(context.Context) (frame.Frame, error) {
	p.Calls = append(p.Calls, "capture")
	return frame.Frame{JPEG: []byte("fake-jpeg"), WidthPx: 2000, HeightPx: 1000, Scale: 2}, nil
}

func (p *FakePlatform) Click(_ context.Context, x, y float64, btn platform.Button, count int) error {
	p.Calls = append(p.Calls, fmt.Sprintf("click(%.0f,%.0f,btn=%d,count=%d)", x, y, btn, count))
	return nil
}

func (p *FakePlatform) Scroll(_ context.Context, x, y float64, down bool, amount int) error {
	p.Calls = append(p.Calls, fmt.Sprintf("scroll(%.0f,%.0f,down=%v,amount=%d)", x, y, down, amount))
	return nil
}

func (p *FakePlatform) Type(_ context.Context, text string) error {
	p.Calls = append(p.Calls, fmt.Sprintf("type(%d chars)", len([]rune(text))))
	return nil
}

func (p *FakePlatform) Hotkey(_ context.Context, keys string) error {
	p.Calls = append(p.Calls, "hotkey("+keys+")")
	return nil
}

func (p *FakePlatform) OpenApp(_ context.Context, name string) error {
	p.Calls = append(p.Calls, "open_app("+name+")")
	return nil
}

// MachineCalls returns recorded calls excluding captures.
func (p *FakePlatform) MachineCalls() []string {
	var out []string
	for _, c := range p.Calls {
		if c != "capture" {
			out = append(out, c)
		}
	}
	return out
}

// FakeModel replays a script of actions, one per Decide call.
type FakeModel struct {
	Script []action.Action
	Calls  int
}

func (m *FakeModel) Decide(_ context.Context, _ vision.Request) (action.Action, error) {
	m.Calls++
	if len(m.Script) == 0 {
		return action.Action{}, errors.New("sim: script exhausted")
	}
	a := m.Script[0]
	m.Script = m.Script[1:]
	return a, nil
}
