package vision

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Sanbin-yu/AirPaw/internal/action"
	"github.com/Sanbin-yu/AirPaw/internal/config"
	"github.com/Sanbin-yu/AirPaw/internal/frame"
)

func TestDecideParsesToolCall(t *testing.T) {
	var gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"tool_calls":[
			{"function":{"name":"click","arguments":"{\"x\":500,\"y\":250}"}}]}}],
			"usage":{"prompt_tokens":100,"completion_tokens":10}}`))
	}))
	defer srv.Close()

	c := New(config.Config{BaseURL: srv.URL, APIKey: "test-key", Model: "test-model"})
	act, err := c.Decide(context.Background(), Request{
		Task: "click the button", Step: 1,
		Frame: frame.Frame{JPEG: []byte("jpeg-bytes"), WidthPx: 2000, HeightPx: 1000, Scale: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	if act.Kind != action.Click || act.X != 500 || act.Y != 250 {
		t.Errorf("action = %+v, want click 500,250", act)
	}
	if gotAuth != "Bearer test-key" {
		t.Errorf("auth header = %q", gotAuth)
	}
	if gotBody["model"] != "test-model" || gotBody["tool_choice"] != "required" {
		t.Errorf("request body model/tool_choice wrong: %v", gotBody["model"])
	}
	raw, _ := json.Marshal(gotBody)
	if !strings.Contains(string(raw), "data:image/jpeg;base64,") {
		t.Error("request does not carry the screenshot")
	}
	if strings.Contains(string(raw), "test-key") {
		t.Error("API key leaked into request body")
	}
}

func TestDecideHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"bad key"}`))
	}))
	defer srv.Close()
	c := New(config.Config{BaseURL: srv.URL, APIKey: "k", Model: "m"})
	_, err := c.Decide(context.Background(), Request{Task: "x", Step: 1,
		Frame: frame.Frame{JPEG: []byte("j"), WidthPx: 10, HeightPx: 10, Scale: 1}})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("err = %v, want HTTP 401 error", err)
	}
}

func TestDecideNoToolCall(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"I cannot see"}}]}`))
	}))
	defer srv.Close()
	c := New(config.Config{BaseURL: srv.URL, APIKey: "k", Model: "m"})
	_, err := c.Decide(context.Background(), Request{Task: "x", Step: 1,
		Frame: frame.Frame{JPEG: []byte("j"), WidthPx: 10, HeightPx: 10, Scale: 1}})
	if err == nil || !strings.Contains(err.Error(), "no action") {
		t.Errorf("err = %v, want no-action error", err)
	}
}
