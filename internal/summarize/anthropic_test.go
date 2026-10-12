package summarize

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vivaswanth-kashyap/standup/internal/config"
)

// These tests describe the Messages API wire format with their own small
// structs on purpose: they must not depend on the production request/response
// types, so they keep passing when the implementation is swapped for the SDK.
//
// System and message content are json.RawMessage because the wire format
// allows either a string or an array of content blocks for both.
type wireRequest struct {
	Model     string          `json:"model"`
	System    json.RawMessage `json:"system"`
	MaxTokens int             `json:"max_tokens"`
	Messages  []struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	} `json:"messages"`
}

type wireContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type wireResponse struct {
	Content    []wireContentBlock `json:"content"`
	StopReason string             `json:"stop_reason,omitempty"`
}

// writeWireResponse sends a 200 response containing a single text block.
func writeWireResponse(t *testing.T, w http.ResponseWriter, text string) {
	t.Helper()
	w.Header().Set("content-type", "application/json")
	err := json.NewEncoder(w).Encode(wireResponse{
		Content:    []wireContentBlock{{Type: "text", Text: text}},
		StopReason: "end_turn",
	})
	if err != nil {
		t.Errorf("encoding response: %v", err)
	}
}

func newTestAnthropic(t *testing.T, handler http.HandlerFunc) *anthropicClient {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	t.Setenv("ANTHROPIC_API_KEY", "test-key")
	c, err := newAnthropicClient(config.SummarizerConfig{
		Provider: "anthropic",
		Model:    "claude-test",
		Endpoint: srv.URL,
	})
	if err != nil {
		t.Fatalf("newAnthropicClient: %v", err)
	}
	return c
}

func TestAnthropic_HappyPath(t *testing.T) {
	c := newTestAnthropic(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/messages" {
			t.Errorf("expected /v1/messages, got %s", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("missing or wrong x-api-key header")
		}
		if r.Header.Get("anthropic-version") == "" {
			t.Errorf("missing anthropic-version header")
		}
		var req wireRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if req.Model != "claude-test" {
			t.Errorf("model not passed through: %q", req.Model)
		}
		if req.MaxTokens != 512 {
			t.Errorf("max_tokens = %d, want 512", req.MaxTokens)
		}
		if len(req.System) == 0 {
			t.Errorf("system prompt empty")
		}
		if len(req.Messages) != 1 || req.Messages[0].Role != "user" || len(req.Messages[0].Content) == 0 {
			t.Errorf("expected one non-empty user message, got %+v", req.Messages)
		}
		writeWireResponse(t, w, "- Added feature\n- Fixed bug")
	})

	sum, err := c.Summarize(context.Background(), RepoInput{
		Name: "x", Commits: []CommitInput{{Hash: "a", Subject: "s", Timestamp: time.Now()}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sum.Bullets) != 2 {
		t.Errorf("expected 2 bullets, got %v", sum.Bullets)
	}
}

func TestAnthropic_MissingAPIKey(t *testing.T) {
	// Empty env var with no explicit APIKeyEnv override.
	t.Setenv("ANTHROPIC_API_KEY", "")
	_, err := newAnthropicClient(config.SummarizerConfig{Provider: "anthropic"})
	if !errors.Is(err, ErrDisabled) {
		t.Errorf("expected ErrDisabled when key missing, got %v", err)
	}
	if !strings.Contains(err.Error(), "ANTHROPIC_API_KEY") {
		t.Errorf("error should name the env var, got %q", err.Error())
	}
}

func TestAnthropic_CustomAPIKeyEnv(t *testing.T) {
	t.Setenv("MY_CLAUDE_KEY", "custom-key")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "custom-key" {
			t.Errorf("custom env not used; got key %q", r.Header.Get("x-api-key"))
		}
		writeWireResponse(t, w, "- ok")
	}))
	defer srv.Close()

	c, err := newAnthropicClient(config.SummarizerConfig{
		Provider:  "anthropic",
		Endpoint:  srv.URL,
		APIKeyEnv: "MY_CLAUDE_KEY",
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	_, err = c.Summarize(context.Background(), RepoInput{Name: "r"})
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}
}

func TestAnthropic_APIError(t *testing.T) {
	c := newTestAnthropic(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":  "error",
			"error": map[string]string{"type": "authentication_error", "message": "invalid api key"},
		})
	})
	_, err := c.Summarize(context.Background(), RepoInput{Name: "r"})
	if err == nil {
		t.Fatalf("expected error on 401")
	}
	if !strings.Contains(err.Error(), "invalid api key") {
		t.Errorf("expected API error message in output, got %q", err.Error())
	}
}

func TestAnthropic_DefaultModel(t *testing.T) {
	os.Setenv("ANTHROPIC_API_KEY", "k")
	defer os.Unsetenv("ANTHROPIC_API_KEY")
	c, err := newAnthropicClient(config.SummarizerConfig{Provider: "anthropic"})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if c.model != DefaultAnthropicModel {
		t.Errorf("expected default model %q, got %q", DefaultAnthropicModel, c.model)
	}
}
