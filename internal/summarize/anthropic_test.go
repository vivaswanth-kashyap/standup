package summarize

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/anthropics/anthropic-sdk-go"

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

func TestAnthropic_TimeoutReturnsErrTimeout(t *testing.T) {
	c := newTestAnthropic(t, func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := c.Summarize(ctx, RepoInput{Name: "r"})
	if !errors.Is(err, ErrTimeout) {
		t.Errorf("expected ErrTimeout, got %v", err)
	}
}

func TestAnthropic_CancelledContextReturnsCanceled(t *testing.T) {
	c := newTestAnthropic(t, func(w http.ResponseWriter, _ *http.Request) {
		writeWireResponse(t, w, "- never reached")
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := c.Summarize(ctx, RepoInput{Name: "r"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
	if errors.Is(err, ErrProviderOffline) || errors.Is(err, ErrTimeout) {
		t.Errorf("cancellation must not be reported as offline or timeout, got %v", err)
	}
}

func TestAnthropic_APIErrorPassesThrough(t *testing.T) {
	var hits atomic.Int32
	c := newTestAnthropic(t, func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":  "error",
			"error": map[string]string{"type": "invalid_request_error", "message": "max_tokens: too large"},
		})
	})

	_, err := c.Summarize(context.Background(), RepoInput{Name: "r"})
	var apierr *anthropic.Error
	if !errors.As(err, &apierr) {
		t.Fatalf("expected *anthropic.Error, got %T: %v", err, err)
	}
	if apierr.StatusCode != http.StatusBadRequest {
		t.Errorf("StatusCode = %d, want 400", apierr.StatusCode)
	}
	if !strings.Contains(err.Error(), "max_tokens: too large") {
		t.Errorf("expected API message in error, got %q", err.Error())
	}
	if errors.Is(err, ErrProviderOffline) {
		t.Errorf("an API error is not an offline provider")
	}
	if n := hits.Load(); n != 1 {
		t.Errorf("a 400 must not be retried; server hit %d times", n)
	}
}

func TestAnthropic_RetryOn429Then200(t *testing.T) {
	var hits atomic.Int32
	c := newTestAnthropic(t, func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) == 1 {
			// Ask for a short wait so the test doesn't sit in SDK backoff.
			w.Header().Set("retry-after-ms", "1")
			w.Header().Set("content-type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"type":  "error",
				"error": map[string]string{"type": "rate_limit_error", "message": "slow down"},
			})
			return
		}
		writeWireResponse(t, w, "- Recovered after retry")
	})

	sum, err := c.Summarize(context.Background(), RepoInput{Name: "r"})
	if err != nil {
		t.Fatalf("expected retry to succeed, got %v", err)
	}
	if len(sum.Bullets) != 1 {
		t.Errorf("expected 1 bullet, got %v", sum.Bullets)
	}
	if n := hits.Load(); n < 2 {
		t.Errorf("server hit %d times, want at least 2 (one retry)", n)
	}
}

func TestAnthropic_RetryBoundByContextDeadline(t *testing.T) {
	var hits atomic.Int32
	c := newTestAnthropic(t, func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("content-type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"type":  "error",
			"error": map[string]string{"type": "rate_limit_error", "message": "slow down"},
		})
	})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := c.Summarize(ctx, RepoInput{Name: "r"})
	if !errors.Is(err, ErrTimeout) {
		t.Errorf("expected ErrTimeout (deadline beats retries), got %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("took %v; retries should not outlive the context deadline", elapsed)
	}
	if hits.Load() == 0 {
		t.Errorf("server was never hit")
	}
}
