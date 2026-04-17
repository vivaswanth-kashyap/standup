package summarize

import (
	"context"
	"sync"
	"time"
)

// Run executes s.Summarize against each input, up to max concurrent calls,
// with a per-call timeout. Results are returned in the same order as inputs.
// A per-repo error is never propagated — it lands in RepoResult.Err so the
// renderer can show a fallback marker without aborting the whole report.
func Run(ctx context.Context, s Summarizer, inputs []RepoInput, max int, perCall time.Duration) []RepoResult {
	if max < 1 {
		max = 1
	}
	results := make([]RepoResult, len(inputs))
	sem := make(chan struct{}, max)
	var wg sync.WaitGroup

	for i, in := range inputs {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int, in RepoInput) {
			defer wg.Done()
			defer func() { <-sem }()

			callCtx := ctx
			if perCall > 0 {
				var cancel context.CancelFunc
				callCtx, cancel = context.WithTimeout(ctx, perCall)
				defer cancel()
			}
			trimmed := TrimForBudget(in, s.TokenBudget())
			sum, err := s.Summarize(callCtx, trimmed)
			r := RepoResult{Name: in.Name, Err: err}
			if err == nil {
				r.Summary = &sum
			}
			results[i] = r
		}(i, in)
	}
	wg.Wait()
	return results
}
