package summarize

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/vivaswanth-kashyap/standup/internal/config"
)

// DefaultAnthropicModel is what we send when the user hasn't set one.
// Haiku 4.5 is cheap, fast, and more than capable for 2-4-bullet summarization.
const DefaultAnthropicModel = "claude-haiku-4-5-20251001"

// anthropicClient talks to the Messages API (`POST /v1/messages`).
// Hand-rolled — we hit exactly one endpoint and the request shape is stable.
type anthropicClient struct {
	endpoint string
	model    string
	apiKey   string
	http     *http.Client
}

func newAnthropicClient(cfg config.SummarizerConfig) (*anthropicClient, error) {
	model := cfg.Model
	if model == "" {
		model = DefaultAnthropicModel
	}

	keyEnv := cfg.APIKeyEnv
	if keyEnv == "" {
		keyEnv = "ANTHROPIC_API_KEY"
	}
	key := os.Getenv(keyEnv)
	if key == "" {
		return nil, fmt.Errorf("%w: set $%s", ErrDisabled, keyEnv)
	}

	endpoint := cfg.Endpoint
	if endpoint == "" {
		endpoint = "https://api.anthropic.com"
	}
	endpoint = strings.TrimRight(endpoint, "/")

	return &anthropicClient{
		endpoint: endpoint,
		model:    model,
		apiKey:   key,
		http:     &http.Client{},
	}, nil
}

func (c *anthropicClient) Name() string { return "anthropic:" + c.model }

// TokenBudget: Haiku/Sonnet/Opus 4.x all support 200k input context.
// Leave generous headroom for system prompt + response.
func (c *anthropicClient) TokenBudget() int { return 150000 }

type anthropicMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type anthropicReq struct {
	Model     string             `json:"model"`
	System    string             `json:"system"`
	Messages  []anthropicMessage `json:"messages"`
	MaxTokens int                `json:"max_tokens"`
}

type anthropicRespContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type anthropicResp struct {
	Content    []anthropicRespContent `json:"content"`
	StopReason string                 `json:"stop_reason"`
	Error      *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (c *anthropicClient) Summarize(ctx context.Context, in RepoInput) (Summary, error) {
	userPrompt := renderUserPrompt(in, time.Now())

	body, err := json.Marshal(anthropicReq{
		Model:     c.model,
		System:    systemPrompt,
		Messages:  []anthropicMessage{{Role: "user", Content: userPrompt}},
		MaxTokens: 512,
	})
	if err != nil {
		return Summary{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return Summary{}, err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return Summary{}, ErrTimeout
		}
		return Summary{}, fmt.Errorf("%w: %v", ErrProviderOffline, err)
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))

	if resp.StatusCode != http.StatusOK {
		var ar anthropicResp
		_ = json.Unmarshal(raw, &ar)
		if ar.Error != nil {
			return Summary{}, fmt.Errorf("anthropic %d %s: %s", resp.StatusCode, ar.Error.Type, ar.Error.Message)
		}
		return Summary{}, fmt.Errorf("anthropic HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var ar anthropicResp
	if err := json.Unmarshal(raw, &ar); err != nil {
		return Summary{}, fmt.Errorf("decoding anthropic response: %w", err)
	}
	var text strings.Builder
	for _, c := range ar.Content {
		if c.Type == "text" {
			text.WriteString(c.Text)
		}
	}

	bullets, err := parseBullets(text.String())
	if err != nil {
		return Summary{}, err
	}
	return Summary{
		Bullets:  bullets,
		Provider: c.Name(),
		Raw:      text.String(),
	}, nil
}
