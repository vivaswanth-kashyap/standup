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
		if r.URL.Path != "/v1/messages" {
			t.Errorf("expected /v1/messages, got %s", r.URL.Path)
		}
		if r.Header.Get("x-api-key") != "test-key" {
			t.Errorf("missing or wrong x-api-key header")
		}
		if r.Header.Get("anthropic-version") == "" {
			t.Errorf("missing anthropic-version header")
		}
		var req anthropicReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if req.Model != "claude-test" {
			t.Errorf("model not passed through: %q", req.Model)
		}
		if req.System == "" {
			t.Errorf("system prompt empty")
		}
		_ = json.NewEncoder(w).Encode(anthropicResp{
			Content: []anthropicRespContent{
				{Type: "text", Text: "- Added feature\n- Fixed bug"},
			},
			StopReason: "end_turn",
		})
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
		_ = json.NewEncoder(w).Encode(anthropicResp{
			Content: []anthropicRespContent{{Type: "text", Text: "- ok"}},
		})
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
		w.WriteHeader(http.StatusUnauthorized)
		_ = json.NewEncoder(w).Encode(map[string]any{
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
