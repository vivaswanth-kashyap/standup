package summarize

import "context"

// noopSummarizer is returned when the summarizer is disabled. Its Summarize
// always returns ErrDisabled; the renderer skips the summary block entirely
// for repos whose result has this error.
type noopSummarizer struct{}

func (noopSummarizer) Name() string { return "none" }

func (noopSummarizer) Summarize(_ context.Context, _ RepoInput) (Summary, error) {
	return Summary{}, ErrDisabled
}

func (noopSummarizer) TokenBudget() int { return 0 }
