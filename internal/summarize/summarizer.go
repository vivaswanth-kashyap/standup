// Package summarize provides LLM-backed summaries of git activity.
//
// A Summarizer takes a RepoInput (repo name, branch, commits, optional diffs)
// and returns a short Summary (2-4 past-tense bullets). Implementations are
// selected at runtime via Build, which reads the user's SummarizerConfig.
//
// All errors are graceful: callers are expected to render a fallback marker
// per repo rather than abort. Sentinel errors (ErrDisabled, ErrProviderOffline,
// ErrTimeout, etc.) are provided for use with errors.Is.
package summarize

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/vivaswanth-kashyap/standup/internal/config"
)

// RepoInput is what the summarizer is asked to summarize: one repo's recent work.
type RepoInput struct {
	Name    string
	Branch  string
	Commits []CommitInput
}

// CommitInput carries the per-commit fields the summarizer can see.
// Diff is populated only when config.SummarizerConfig.IncludeDiffs is true
// and the orchestrator's budget allowed it to be included.
type CommitInput struct {
	Hash      string
	Subject   string
	Timestamp time.Time
	Diff      string
	Truncated bool
}

// Summary is the model's output, parsed into bullets ready for rendering.
type Summary struct {
	Bullets  []string
	Provider string
	Raw      string
}

// RepoResult pairs a RepoInput with the Summary (or error) the summarizer produced.
// Exactly one of Summary or Err is non-nil for a given result.
type RepoResult struct {
	Name    string
	Summary *Summary
	Err     error
}

// Summarizer is the interface every provider implementation satisfies.
type Summarizer interface {
	// Name returns a short provider identifier (e.g. "ollama:qwen2.5:7b-instruct")
	// used in Summary.Provider and in error messages.
	Name() string
	// Summarize must respect ctx cancellation and deadlines. Per-call timeouts
	// are the orchestrator's responsibility, not the implementation's.
	Summarize(ctx context.Context, in RepoInput) (Summary, error)
	// TokenBudget returns the maximum estimated prompt-input tokens this
	// summarizer can safely handle. The orchestrator uses it to trim per-commit
	// diffs before calling Summarize. Return 0 for "unlimited / trust the caller".
	TokenBudget() int
}

// Sentinel errors. Renderer uses errors.Is to pick the human-facing marker.
var (
	ErrDisabled        = errors.New("summarizer disabled")
	ErrProviderOffline = errors.New("provider offline")
	ErrTimeout         = errors.New("summarizer timed out")
	ErrParseFailed     = errors.New("could not parse model output")
	ErrContextExceeded = errors.New("context too large")
)

// contextErr reports why ctx stopped, in terms callers can act on: ErrTimeout
// for a deadline, context.Canceled for a cancel (e.g. Ctrl-C). It returns nil
// if ctx is still live, meaning a failure came from somewhere else.
//
// Providers check this before looking at the transport error: the context is
// the ground truth for "I stopped", whereas how an HTTP client or SDK wraps
// the resulting error can change between versions.
func contextErr(ctx context.Context) error {
	switch err := ctx.Err(); {
	case errors.Is(err, context.DeadlineExceeded):
		return ErrTimeout
	case errors.Is(err, context.Canceled):
		return context.Canceled
	default:
		return nil
	}
}

// Build returns a Summarizer from cfg. An empty or "none" provider yields the
// noop summarizer along with ErrDisabled, so callers can distinguish
// "deliberately off" from "misconfigured".
func Build(cfg config.SummarizerConfig) (Summarizer, error) {
	switch cfg.Provider {
	case "", "none":
		return noopSummarizer{}, ErrDisabled
	case "ollama":
		return newOllamaClient(cfg), nil
	case "anthropic":
		c, err := newAnthropicClient(cfg)
		if err != nil {
			return noopSummarizer{}, err
		}
		return c, nil
	default:
		return noopSummarizer{}, fmt.Errorf("unknown summarizer provider: %q", cfg.Provider)
	}
}
