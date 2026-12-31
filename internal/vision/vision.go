// Package vision talks to an OpenAI-compatible chat completions
// endpoint: screenshot + task in, one structured action out.
//
// v0.1 is deliberately non-streaming (one request, one action). Streaming
// with early coordinate aim is a v0.2 latency optimization.
package vision

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Sanbin-yu/AirPaw/internal/action"
	"github.com/Sanbin-yu/AirPaw/internal/config"
	"github.com/Sanbin-yu/AirPaw/internal/frame"
)

const systemPrompt = `You are AirPaw, an agent that operates a macOS computer for the user.
You see a screenshot of the main display and must respond with exactly one function call: the next action.

Rules:
- Coordinates are normalized integers 0-1000 relative to the screenshot (0,0 top-left; 1000,1000 bottom-right). Aim at the center of the target element.
- One action per response. After it runs you will see a fresh screenshot.
- Prefer open_app over clicking Dock icons. Prefer hotkeys (cmd+c, cmd+v, cmd+s) over menus when equivalent.
- Prefer keyboard input over clicking small buttons: in Calculator type the expression (e.g. 123+456, use / for division and * for multiplication) and press return instead of clicking digit buttons. Same for forms and search boxes: click once to focus, then type.
- To search inside an app: click the search field ONCE, type the query, press return, then read the results. Never click the search field repeatedly.
- If the information the task asks for is already visible on screen, reply immediately. Do not click around to confirm.
- Sidebar items are close together: click the exact label text of the item you want, not near it. If the item is not visible, scroll the sidebar first.
- Once open_app has run for the target app, that app is open: do not open it again and do not use Spotlight (cmd+space) to find it. Act inside its window instead (for a new document/note, cmd+n; then type).
- Look at the menu bar in the screenshot: it names the frontmost app. If it already is the target app, work in the window below it.
- Before anything irreversible or outward-facing (sending a message, deleting, paying, submitting a form), call ask_confirm first and only proceed after approval.
- If the task is complete, call done with a one-line summary. If you need to tell the user something or cannot proceed, call reply.
- If the screen is still loading, call wait.
- Never invent UI elements you cannot see. If a target is not visible, scroll or open the right app first.
- The step history lists actions already taken. Do not repeat an action that already ran; move on to the next part of the task.
- If the screenshot looks unchanged after your last action, that action did not have the expected effect: try a different approach instead of repeating it.
- After creating a new document/note (cmd+n), the text cursor is already in the editor: your next action should be type with the requested text. Do not wait, do not switch apps (cmd+tab), do not click around first.`

// Request is one decision the model must make.
type Request struct {
	Task    string
	Step    int
	Frame   frame.Frame
	History []string // one line per previous step, oldest first
}

// Client is an OpenAI-compatible model client.
type Client struct {
	cfg  config.Config
	http *http.Client
}

// New builds a client from config.
func New(cfg config.Config) *Client {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &Client{cfg: cfg, http: &http.Client{Timeout: timeout}}
}

type chatRequest struct {
	Model      string           `json:"model"`
	Messages   []map[string]any `json:"messages"`
	Tools      []map[string]any `json:"tools"`
	ToolChoice string           `json:"tool_choice"`
}

type chatResponse struct {
	Choices []struct {
		Message struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// Decide asks the model for the next action.
func (c *Client) Decide(ctx context.Context, req Request) (action.Action, error) {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Task: %s\nStep: %d\n", req.Task, req.Step)
	if len(req.History) > 0 {
		sb.WriteString("Previous steps:\n")
		for _, h := range req.History {
			sb.WriteString("- " + h + "\n")
		}
	}
	sb.WriteString("Here is the current screenshot. Choose the next action.")
	img := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(req.Frame.JPEG)
	body, err := json.Marshal(chatRequest{
		Model: c.cfg.Model,
		Messages: []map[string]any{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": []map[string]any{
				{"type": "text", "text": sb.String()},
				{"type": "image_url", "image_url": map[string]any{"url": img}},
			}},
		},
		Tools:      action.Tools(),
		ToolChoice: "required",
	})
	if err != nil {
		return action.Action{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.cfg.BaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return action.Action{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.APIKey)
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return action.Action{}, fmt.Errorf("model request: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return action.Action{}, err
	}
	if resp.StatusCode != http.StatusOK {
		return action.Action{}, fmt.Errorf("model request: HTTP %d: %s",
			resp.StatusCode, truncate(string(data), 300))
	}
	var cr chatResponse
	if err := json.Unmarshal(data, &cr); err != nil {
		return action.Action{}, fmt.Errorf("model response: %w", err)
	}
	if len(cr.Choices) == 0 || len(cr.Choices[0].Message.ToolCalls) == 0 {
		content := ""
		if len(cr.Choices) > 0 {
			content = truncate(cr.Choices[0].Message.Content, 200)
		}
		return action.Action{}, fmt.Errorf("model returned no action (content: %q)", content)
	}
	fn := cr.Choices[0].Message.ToolCalls[0].Function
	return action.Parse(fn.Name, fn.Arguments)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
