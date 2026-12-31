// Package logx writes one JSON object per step to a JSONL file, so a
// run can be reviewed afterwards. Typed/replied text is recorded by
// length only; screenshots and API keys never enter the log.
package logx

import (
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/Sanbin-yu/AirPaw/internal/action"
)

// Entry is one logged step.
type Entry struct {
	Time       string `json:"time"`
	Step       int    `json:"step"`
	Action     string `json:"action"`
	X          int    `json:"x,omitempty"`
	Y          int    `json:"y,omitempty"`
	Detail     string `json:"detail,omitempty"` // keys / app name / direction
	TextLen    int    `json:"text_len,omitempty"`
	DryRun     bool   `json:"dry_run"`
	Result     string `json:"result"`
	Error      string `json:"error,omitempty"`
	DurationMS int64  `json:"duration_ms"`
}

// Logger appends entries to a file. Safe for concurrent use.
type Logger struct {
	mu  sync.Mutex
	f   *os.File
	enc *json.Encoder
}

// New opens (creating if needed) the JSONL log file for appending.
func New(path string) (*Logger, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &Logger{f: f, enc: json.NewEncoder(f)}, nil
}

// Step records one agent step.
func (l *Logger) Step(step int, a action.Action, dryRun bool, result string, err error, d time.Duration) {
	if l == nil {
		return
	}
	e := Entry{
		Time: time.Now().Format(time.RFC3339), Step: step,
		Action: string(a.Kind), X: a.X, Y: a.Y,
		DryRun: dryRun, Result: result, DurationMS: d.Milliseconds(),
	}
	switch a.Kind {
	case action.Type, action.Reply:
		e.TextLen = len([]rune(a.Text))
	case action.Hotkey:
		e.Detail = a.Keys
	case action.OpenApp:
		e.Detail = a.Name
	case action.Scroll:
		e.Detail = a.Direction
	case action.AskConfirm:
		e.TextLen = len([]rune(a.What))
	}
	if err != nil {
		e.Error = err.Error()
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.enc.Encode(e)
}

// Close closes the log file.
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	return l.f.Close()
}
