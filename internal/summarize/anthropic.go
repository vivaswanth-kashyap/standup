package summarize

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/vivaswanth-kashyap/standup/internal/config"
)

// DefaultAnthropicModel is what we send when the user hasn't set one.
// Haiku 4.5 is cheap, fast, and more than capable for 2-4-bullet summarization.
const DefaultAnthropicModel = "claude-haiku-4-5-20251001"

const (
	// anthropicMaxTokens caps the response; 2-4 one-line bullets fit easily.
	anthropicMaxTokens = 512

	// anthropicMaxRetries is how many times the SDK retries transient failures
	// (connection errors, 408/409/429, 5xx). The per-repo context deadline set by
	// the orchestrator still bounds the total time across all attempts.
	anthropicMaxRetries = 2
)

// anthropicClient summarizes via the Messages API using the official SDK.
type anthropicClient struct {
	client anthropic.Client
	model  string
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

	// Always pass the base URL explicitly so nothing outside our config can
	// redirect prompts (which may contain diffs) to another host.
	endpoint := cfg.Endpoint
	if endpoint == "" {
		endpoint = "https://api.anthropic.com"
	}
	endpoint = strings.TrimRight(endpoint, "/")

	return &anthropicClient{
		client: anthropic.NewClient(
			option.WithAPIKey(key),
			option.WithBaseURL(endpoint),
			option.WithMaxRetries(anthropicMaxRetries),
		),
		model: model,
	}, nil
}

func (c *anthropicClient) Name() string { return "anthropic:" + c.model }

// TokenBudget: Haiku/Sonnet/Opus 4.x all support 200k input context.
// Leave generous headroom for system prompt + response.
func (c *anthropicClient) TokenBudget() int { return 150000 }

func (c *anthropicClient) Summarize(ctx context.Context, in RepoInput) (Summary, error) {
	userPrompt := renderUserPrompt(in, time.Now())

	resp, err := c.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(c.model),
		MaxTokens: anthropicMaxTokens,
		System:    []anthropic.TextBlockParam{{Text: systemPrompt}},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(userPrompt)),
		},
	})
	if err != nil {
		return Summary{}, mapCtxErr(ctx, err)
	}

	var text strings.Builder
	for _, block := range resp.Content {
		if tb, ok := block.AsAny().(anthropic.TextBlock); ok {
			text.WriteString(tb.Text)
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

// mapCtxErr turns an SDK error into one of our sentinel errors:
//
//   - the context hit its deadline: ErrTimeout
//   - the context was cancelled: context.Canceled
//   - the API answered with an error status: the *anthropic.Error as-is (its
//     message includes the status and the API's error text)
//   - anything else (connection refused, DNS, ...): ErrProviderOffline
//
// The context is checked first because it is the ground truth for "I stopped";
// the SDK's error wrapping around it may change. This also matters with SDK
// retries: when the deadline fires mid-backoff, the SDK returns a context
// error, and it is reported as a timeout rather than a retry failure.
func mapCtxErr(ctx context.Context, err error) error {
	if cerr := contextErr(ctx); cerr != nil {
		return cerr
	}
	var apierr *anthropic.Error
	if errors.As(err, &apierr) {
		return err
	}
	return fmt.Errorf("%w: %v", ErrProviderOffline, err)
}
