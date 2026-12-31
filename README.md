# AirPaw

**Say it, and a paw does it.**

AirPaw is a voice-style computer agent for macOS, written in Go. You describe
a task in plain words; AirPaw looks at your screen, decides the next action,
operates the mouse and keyboard, looks again, and repeats until the task is
done. It is an open-source take on the experience of ChatGPT Skydive,
inspired by the Windows project [SayHand](https://github.com/Lenfaa/SayHand).

> **Status: v0.1 in development.** The core loop (screenshot → model →
> structured action → execute → fresh screenshot) works from the CLI with
> text tasks. Voice input, the floating ball UI, and global hotkeys are
> planned for v0.2/v0.3. macOS only for now; the platform layer is isolated
> so Windows can follow without touching the core.

## How it works

1. Capture the main display, compress it, send it to a vision model.
2. The model replies with exactly one structured action (function calling):
   `click`, `double_click`, `right_click`, `scroll`, `type`, `hotkey`,
   `open_app`, `wait`, `ask_confirm`, `reply`, or `done`.
   Coordinates are normalized 0–1000 relative to the screenshot.
3. The executor validates and carries out the action.
4. Take a fresh screenshot and repeat, up to 30 steps.

The model endpoint is any OpenAI-compatible API; `base_url`, API key, and
model name are configurable.

## Run it

Requires Go 1.23+ and macOS. AirPaw needs **Screen Recording** permission
(to see the screen) and **Accessibility** permission (to click and type)
for your terminal app: System Settings → Privacy & Security.

```bash
export AIRPAW_BASE_URL="https://api.openai.com/v1"   # any OpenAI-compatible endpoint
export AIRPAW_API_KEY="sk-..."
export AIRPAW_MODEL="<a vision model with tool calling>"

go run ./cmd/airpaw "open Notes and write hello"
```

### Dry-run first

Dry-run is the default: AirPaw prints every action it *would* take and
touches nothing. Only when the plan looks right, let it act:

```bash
go run ./cmd/airpaw --execute "open Notes and write hello"
```

Every step is logged as JSONL to `~/.airpaw/logs/` (typed text is recorded
by length only; screenshots and your API key never enter the log).
Ctrl+C stops a run immediately.

## Safety

- Dry-run by default; `--execute` is an explicit opt-in.
- The model must call `ask_confirm` before irreversible or outward-facing
  steps (sending, deleting, paying); you approve each one in the terminal.
- Hard cap of 30 steps per task (`--max-steps`).
- Screenshots leave your machine only as model requests to the endpoint
  *you* configured. The model can still misclick — watch it work, and
  don't point it at anything you can't undo.

## Layout

```
cmd/airpaw/            CLI entry point
internal/agent/        the main loop and its safety rules
internal/action/       the 11 actions, validation, tool schema
internal/vision/       OpenAI-compatible model client
internal/frame/        screenshots and coordinate conversion
internal/executor/     carries out actions (dry-run aware)
internal/platform/     OS interface; darwin/ is the macOS implementation
internal/config/       environment configuration
internal/logx/         JSONL step log
internal/sim/          fake platform + scripted model for tests
```

## License

MIT. See [LICENSE](LICENSE).
