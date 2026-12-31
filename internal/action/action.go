// Package action defines the structured actions the model may request.
//
// The model never touches the machine directly: it picks one of these
// actions (as a function call) and the executor carries it out after
// validation. Coordinates are normalized to 0-1000 relative to the
// screenshot the model saw, so Retina scaling never leaks into the model.
package action

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Kind is one of the eleven v0.1 actions.
type Kind string

const (
	Click       Kind = "click"
	DoubleClick Kind = "double_click"
	RightClick  Kind = "right_click"
	Scroll      Kind = "scroll"
	Type        Kind = "type"
	Hotkey      Kind = "hotkey"
	OpenApp     Kind = "open_app"
	Wait        Kind = "wait"
	AskConfirm  Kind = "ask_confirm"
	Reply       Kind = "reply"
	Done        Kind = "done"
)

// Action is a single validated model request. Only the fields relevant to
// Kind are set.
type Action struct {
	Kind      Kind   `json:"kind"`
	X         int    `json:"x,omitempty"`         // 0-1000, click/scroll
	Y         int    `json:"y,omitempty"`         // 0-1000, click/scroll
	Direction string `json:"direction,omitempty"` // scroll: "up" | "down"
	Amount    int    `json:"amount,omitempty"`    // scroll notches, 1-20
	Text      string `json:"text,omitempty"`      // type / reply
	Keys      string `json:"keys,omitempty"`      // hotkey, e.g. "cmd+shift+s"
	Name      string `json:"name,omitempty"`      // open_app
	Seconds   int    `json:"seconds,omitempty"`   // wait, 0-30
	What      string `json:"what,omitempty"`      // ask_confirm
	Finished  bool   `json:"finished,omitempty"`  // reply: nothing left to do
	Summary   string `json:"summary,omitempty"`   // done
}

// raw mirrors the JSON arguments of a function call.
type raw struct {
	X         *int   `json:"x"`
	Y         *int   `json:"y"`
	Direction string `json:"direction"`
	Amount    *int   `json:"amount"`
	Text      string `json:"text"`
	Keys      string `json:"keys"`
	Name      string `json:"name"`
	Seconds   *int   `json:"seconds"`
	What      string `json:"what"`
	Finished  bool   `json:"finished"`
	Summary   string `json:"summary"`
}

// Parse turns a model function call (name + JSON arguments) into a
// validated Action.
func Parse(name, argsJSON string) (Action, error) {
	kind := Kind(name)
	var r raw
	if strings.TrimSpace(argsJSON) != "" {
		if err := json.Unmarshal([]byte(argsJSON), &r); err != nil {
			return Action{}, fmt.Errorf("action %s: bad arguments: %w", name, err)
		}
	}
	a := Action{Kind: kind, Direction: r.Direction, Text: r.Text, Keys: r.Keys,
		Name: r.Name, What: r.What, Finished: r.Finished, Summary: r.Summary}
	if r.X != nil {
		a.X = *r.X
	}
	if r.Y != nil {
		a.Y = *r.Y
	}
	if r.Amount != nil {
		a.Amount = *r.Amount
	}
	if r.Seconds != nil {
		a.Seconds = *r.Seconds
	}
	// Coordinate actions must carry both coordinates; a missing one would
	// silently become 0 and click the top-left corner.
	switch kind {
	case Click, DoubleClick, RightClick, Scroll:
		if r.X == nil || r.Y == nil {
			return Action{}, fmt.Errorf("action %s: x and y are required", name)
		}
	}
	if err := a.Validate(); err != nil {
		return Action{}, err
	}
	return a, nil
}

var modifiers = map[string]bool{
	"cmd": true, "command": true, "ctrl": true, "control": true,
	"alt": true, "option": true, "shift": true, "fn": true,
}

var specialKeys = map[string]bool{
	"enter": true, "return": true, "tab": true, "esc": true, "escape": true,
	"space": true, "delete": true, "backspace": true,
	"up": true, "down": true, "left": true, "right": true,
	"home": true, "end": true, "pageup": true, "pagedown": true,
}

// Validate checks an action against the v0.1 rules.
func (a Action) Validate() error {
	coord := func() error {
		if a.X < 0 || a.X > 1000 || a.Y < 0 || a.Y > 1000 {
			return fmt.Errorf("action %s: coordinates (%d,%d) outside 0-1000", a.Kind, a.X, a.Y)
		}
		return nil
	}
	switch a.Kind {
	case Click, DoubleClick, RightClick:
		return coord()
	case Scroll:
		if err := coord(); err != nil {
			return err
		}
		if a.Direction != "up" && a.Direction != "down" {
			return fmt.Errorf("action scroll: direction must be up or down, got %q", a.Direction)
		}
		if a.Amount < 1 || a.Amount > 20 {
			return fmt.Errorf("action scroll: amount %d outside 1-20", a.Amount)
		}
	case Type:
		if a.Text == "" {
			return fmt.Errorf("action type: text is empty")
		}
		if len(a.Text) > 4000 {
			return fmt.Errorf("action type: text too long (%d chars)", len(a.Text))
		}
	case Hotkey:
		return validateHotkey(a.Keys)
	case OpenApp:
		if strings.TrimSpace(a.Name) == "" {
			return fmt.Errorf("action open_app: name is empty")
		}
	case Wait:
		if a.Seconds < 0 || a.Seconds > 30 {
			return fmt.Errorf("action wait: seconds %d outside 0-30", a.Seconds)
		}
	case AskConfirm:
		if strings.TrimSpace(a.What) == "" {
			return fmt.Errorf("action ask_confirm: what is empty")
		}
	case Reply:
		if strings.TrimSpace(a.Text) == "" {
			return fmt.Errorf("action reply: text is empty")
		}
	case Done:
		// summary optional
	default:
		return fmt.Errorf("unknown action %q", string(a.Kind))
	}
	return nil
}

func validateHotkey(keys string) error {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(keys)), "+")
	if len(parts) == 0 || parts[0] == "" {
		return fmt.Errorf("action hotkey: keys is empty")
	}
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return fmt.Errorf("action hotkey: empty part in %q", keys)
		}
		last := i == len(parts)-1
		if !last && !modifiers[p] {
			return fmt.Errorf("action hotkey: %q is not a modifier", p)
		}
		if last && !modifiers[p] && !specialKeys[p] && len([]rune(p)) != 1 {
			return fmt.Errorf("action hotkey: unsupported key %q", p)
		}
	}
	return nil
}

// Tools returns the OpenAI-compatible function-calling schema for all
// eleven actions.
func Tools() []map[string]any {
	intCoord := map[string]any{"type": "integer", "minimum": 0, "maximum": 1000,
		"description": "Normalized coordinate, 0-1000 relative to the screenshot."}
	str := map[string]any{"type": "string"}
	tool := func(name, desc string, props map[string]any, required ...string) map[string]any {
		params := map[string]any{"type": "object", "properties": props}
		if len(required) > 0 {
			params["required"] = required
		}
		return map[string]any{"type": "function", "function": map[string]any{
			"name": name, "description": desc, "parameters": params}}
	}
	xy := map[string]any{"x": intCoord, "y": intCoord}
	return []map[string]any{
		tool("click", "Click at a point on the screen.", xy, "x", "y"),
		tool("double_click", "Double-click at a point on the screen.", xy, "x", "y"),
		tool("right_click", "Right-click at a point on the screen.", xy, "x", "y"),
		tool("scroll", "Scroll at a point on the screen.", map[string]any{
			"x": intCoord, "y": intCoord,
			"direction": map[string]any{"type": "string", "enum": []string{"up", "down"}},
			"amount":    map[string]any{"type": "integer", "minimum": 1, "maximum": 20},
		}, "x", "y", "direction", "amount"),
		tool("type", "Type text into the focused field.", map[string]any{"text": str}, "text"),
		tool("hotkey", "Press a key combination, e.g. cmd+c or cmd+shift+s.", map[string]any{"keys": str}, "keys"),
		tool("open_app", "Open an application by name.", map[string]any{"name": str}, "name"),
		tool("wait", "Wait for the screen to settle or load.", map[string]any{
			"seconds": map[string]any{"type": "integer", "minimum": 0, "maximum": 30}}, "seconds"),
		tool("ask_confirm", "Ask the user before a risky step (sending, deleting, paying).",
			map[string]any{"what": str}, "what"),
		tool("reply", "Say something to the user. Set finished=true when nothing is left to do.",
			map[string]any{"text": str, "finished": map[string]any{"type": "boolean"}}, "text"),
		tool("done", "The task is complete.", map[string]any{"summary": str}),
	}
}
