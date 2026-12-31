// Package config loads AirPaw settings from the environment.
// Command-line flags in main override these values.
package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Config is everything v0.1 needs to run.
type Config struct {
	BaseURL string        // OpenAI-compatible endpoint, e.g. https://api.openai.com/v1
	APIKey  string        // never logged
	Model   string        // vision + tool-calling model name
	Timeout time.Duration // per model request
}

// FromEnv reads AIRPAW_BASE_URL / AIRPAW_API_KEY / AIRPAW_MODEL.
func FromEnv() Config {
	return Config{
		BaseURL: strings.TrimRight(os.Getenv("AIRPAW_BASE_URL"), "/"),
		APIKey:  os.Getenv("AIRPAW_API_KEY"),
		Model:   os.Getenv("AIRPAW_MODEL"),
		Timeout: 60 * time.Second,
	}
}

// Validate reports what is missing, without echoing any secret.
func (c Config) Validate() error {
	var missing []string
	if c.BaseURL == "" {
		missing = append(missing, "AIRPAW_BASE_URL (or --base-url)")
	}
	if c.APIKey == "" {
		missing = append(missing, "AIRPAW_API_KEY")
	}
	if c.Model == "" {
		missing = append(missing, "AIRPAW_MODEL (or --model)")
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing configuration: %s", strings.Join(missing, ", "))
	}
	return nil
}
