package summarize

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/vivaswanth-kashyap/standup/internal/config"
)

// ollamaClient talks to a local Ollama server over HTTP (`POST /api/chat`).
// We buffer the response rather than stream — for 2-4 bullets the first-token
// latency win isn't worth the parsing complexity.
type ollamaClient struct {
	endpoint string
	model    string
	http     *http.Client
}

func newOllamaClient(cfg config.SummarizerConfig) *ollamaClient {
	endpoint := cfg.Endpoint
	if endpoint == "" {
		endpoint = "http://localhost:11434"
	}
	endpoint = strings.TrimRight(endpoint, "/")
	return &ollamaClient{
		endpoint: endpoint,
		model:    cfg.Model,
		http:     &http.Client{}, // per-call timeout comes from ctx
	}
}

func (c *ollamaClient) Name() string { return "ollama:" + c.model }

// TokenBudget is deliberately conservative: we assume a worst-case 8K-context
// local model (the common default for qwen / llama 8B) and reserve headroom
// for the system prompt + response.
func (c *ollamaClient) TokenBudget() int { return 6000 }

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaChatReq struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Stream   bool            `json:"stream"`
	Options  map[string]any  `json:"options,omitempty"`
}

type ollamaChatResp struct {
	Message ollamaMessage `json:"message"`
	Done    bool          `json:"done"`
}

func (c *ollamaClient) Summarize(ctx context.Context, in RepoInput) (Summary, error) {
	now := time.Now()
	userPrompt := renderUserPrompt(in, now)

	body, err := json.Marshal(ollamaChatReq{
		Model: c.model,
		Messages: []ollamaMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Stream: false,
		Options: map[string]any{
			"temperature": 0.2,
		},
	})
	if err != nil {
		return Summary{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return Summary{}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return Summary{}, ErrTimeout
		}
		return Summary{}, fmt.Errorf("%w: %v", ErrProviderOffline, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return Summary{}, fmt.Errorf("%w: model %q not found — try `ollama pull %s`", ErrProviderOffline, c.model, c.model)
	}
	if resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return Summary{}, fmt.Errorf("ollama HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	var out ollamaChatResp
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return Summary{}, fmt.Errorf("decoding ollama response: %w", err)
	}

	bullets, err := parseBullets(out.Message.Content)
	if err != nil {
		return Summary{}, err
	}
	return Summary{
		Bullets:  bullets,
		Provider: c.Name(),
		Raw:      out.Message.Content,
	}, nil
}
