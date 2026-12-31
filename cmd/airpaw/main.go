// Command airpaw runs one voice-style computer task from the terminal.
//
// Dry-run is the default: AirPaw prints the actions it would take and
// touches nothing. Pass --execute to let it really operate the machine.
package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/Sanbin-yu/AirPaw/internal/agent"
	"github.com/Sanbin-yu/AirPaw/internal/config"
	"github.com/Sanbin-yu/AirPaw/internal/executor"
	"github.com/Sanbin-yu/AirPaw/internal/logx"
	"github.com/Sanbin-yu/AirPaw/internal/platform/darwin"
	"github.com/Sanbin-yu/AirPaw/internal/vision"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "airpaw:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg := config.FromEnv()
	execute := flag.Bool("execute", false, "really operate the machine (default: dry-run, print only)")
	maxSteps := flag.Int("max-steps", 30, "maximum actions per task")
	baseURL := flag.String("base-url", "", "OpenAI-compatible base URL (overrides AIRPAW_BASE_URL)")
	model := flag.String("model", "", "model name (overrides AIRPAW_MODEL)")
	logPath := flag.String("log", "", "JSONL step log path (default: ~/.airpaw/logs/<time>.jsonl)")
	flag.Parse()

	if *baseURL != "" {
		cfg.BaseURL = strings.TrimRight(*baseURL, "/")
	}
	if *model != "" {
		cfg.Model = *model
	}
	if err := cfg.Validate(); err != nil {
		return err
	}
	task := strings.TrimSpace(strings.Join(flag.Args(), " "))
	if task == "" {
		return fmt.Errorf("usage: airpaw [--execute] [--max-steps N] \"task in plain words\"")
	}

	if *logPath == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dir := filepath.Join(home, ".airpaw", "logs")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
		*logPath = filepath.Join(dir, time.Now().Format("20060102-150405")+".jsonl")
	}
	logger, err := logx.New(*logPath)
	if err != nil {
		return err
	}
	defer logger.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	plat := darwin.New()
	ag := &agent.Agent{
		Platform: plat,
		Model:    vision.New(cfg),
		Executor: &executor.Executor{Platform: plat, DryRun: !*execute},
		Confirm:  confirmCLI,
		Logger:   logger,
		MaxSteps: *maxSteps,
		OnStep: func(step int, desc string) {
			fmt.Printf("[%d] %s\n", step, desc)
		},
		OnReply: func(text string) {
			fmt.Println("AirPaw:", text)
		},
	}
	if !*execute {
		fmt.Println("dry-run mode: printing actions only, nothing will be touched. Use --execute to act.")
	}
	res, err := ag.Run(ctx, task)
	if err != nil {
		return err
	}
	fmt.Printf("finished: status=%s steps=%d %s\nlog: %s\n", res.Status, res.Steps, res.Summary, *logPath)
	return nil
}

func confirmCLI(ctx context.Context, what string) (bool, error) {
	fmt.Printf("AirPaw wants to: %s\nApprove? [y/N] ", what)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return false, nil // EOF counts as no
	}
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes", nil
}
