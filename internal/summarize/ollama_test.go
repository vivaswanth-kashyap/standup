package summarize

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vivaswanth-kashyap/standup/internal/config"
)

func newTestOllama(t *testing.T, handler http.HandlerFunc) *ollamaClient {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return newOllamaClient(config.SummarizerConfig{
		Provider: "ollama",
		Model:    "qwen2.5:7b-instruct",
		Endpoint: srv.URL,
	})
}

func TestOllama_HappyPath(t *testing.T) {
	c := newTestOllama(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/chat" {
			t.Errorf("expected /api/chat, got %s", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		var req ollamaChatReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		if req.Stream {
			t.Errorf("stream should be false")
		}
		if len(req.Messages) != 2 || req.Messages[0].Role != "system" || req.Messages[1].Role != "user" {
			t.Errorf("unexpected message shape: %+v", req.Messages)
		}
		_ = json.NewEncoder(w).Encode(ollamaChatResp{
			Message: ollamaMessage{Role: "assistant", Content: "- Added renderer\n- Fixed typo"},
			Done:    true,
		})
	})

	sum, err := c.Summarize(context.Background(), RepoInput{
		Name: "standup", Branch: "main",
		Commits: []CommitInput{{Hash: "abc", Subject: "add renderer", Timestamp: time.Now()}},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(sum.Bullets) != 2 {
		t.Errorf("expected 2 bullets, got %v", sum.Bullets)
	}
	if !strings.Contains(sum.Provider, "qwen2.5") {
		t.Errorf("provider should mention model, got %q", sum.Provider)
	}
}

func TestOllama_Model404(t *testing.T) {
	c := newTestOllama(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "model not found", http.StatusNotFound)
	})
	_, err := c.Summarize(context.Background(), RepoInput{Name: "x"})
	if !errors.Is(err, ErrProviderOffline) {
		t.Errorf("expected ErrProviderOffline on 404, got %v", err)
	}
	if !strings.Contains(err.Error(), "ollama pull") {
		t.Errorf("expected pull hint in error, got %q", err.Error())
	}
}

func TestOllama_ConnectionRefused(t *testing.T) {
	c := newOllamaClient(config.SummarizerConfig{
		Provider: "ollama",
		Model:    "qwen2.5",
		Endpoint: "http://127.0.0.1:1", // reserved port, refused
	})
	_, err := c.Summarize(context.Background(), RepoInput{Name: "x"})
	if !errors.Is(err, ErrProviderOffline) {
		t.Errorf("expected ErrProviderOffline on connection refused, got %v", err)
	}
}

func TestOllama_CancelledContextReturnsCanceled(t *testing.T) {
	// Use a pre-cancelled context to force an immediate error without the
	// flaky http server cleanup that comes with a hanging handler.
	c := newTestOllama(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(ollamaChatResp{Message: ollamaMessage{Content: "- x"}})
	})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := c.Summarize(ctx, RepoInput{Name: "x"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
	if errors.Is(err, ErrProviderOffline) || errors.Is(err, ErrTimeout) {
		t.Errorf("cancellation must not be reported as offline or timeout, got %v", err)
	}
}

func TestOllama_TimeoutReturnsErrTimeout(t *testing.T) {
	c := newTestOllama(t, func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(300 * time.Millisecond)
	})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err := c.Summarize(ctx, RepoInput{Name: "x"})
	if !errors.Is(err, ErrTimeout) {
		t.Errorf("expected ErrTimeout, got %v", err)
	}
}

func TestOllama_ParseFailed(t *testing.T) {
	c := newTestOllama(t, func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(ollamaChatResp{
			Message: ollamaMessage{Role: "assistant", Content: "   "},
			Done:    true,
		})
	})
	_, err := c.Summarize(context.Background(), RepoInput{Name: "x"})
	if !errors.Is(err, ErrParseFailed) {
		t.Errorf("expected ErrParseFailed on empty content, got %v", err)
	}
}
