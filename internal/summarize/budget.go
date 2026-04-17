package summarize

// TrimForBudget returns a RepoInput whose estimated prompt size fits within
// tokenBudget, by progressively dropping per-commit diffs from oldest to newest.
// Dropped commits keep Truncated=true so the prompt can annotate them.
// If tokenBudget is 0 the input is returned unchanged.
func TrimForBudget(in RepoInput, tokenBudget int) RepoInput {
	if tokenBudget <= 0 {
		return in
	}
	if estimateTokens(in) <= tokenBudget {
		return in
	}

	// Work on a clone so callers keep their original.
	out := RepoInput{Name: in.Name, Branch: in.Branch, Commits: make([]CommitInput, len(in.Commits))}
	copy(out.Commits, in.Commits)

	// Commits come from `git log` (newest-first), so oldest is at the end.
	for i := len(out.Commits) - 1; i >= 0; i-- {
		if out.Commits[i].Diff == "" {
			continue
		}
		out.Commits[i].Diff = ""
		out.Commits[i].Truncated = true
		if estimateTokens(out) <= tokenBudget {
			return out
		}
	}
	return out
}

// estimateTokens is a deliberately pessimistic char-count heuristic — code
// tokenizes denser than prose, so we'd rather drop diffs too aggressively than
// blow the model's context window.
func estimateTokens(in RepoInput) int {
	n := len(in.Name) + len(in.Branch) + 32
	for _, c := range in.Commits {
		n += len(c.Hash) + len(c.Subject) + len(c.Diff) + 32
	}
	return n / 3
}
