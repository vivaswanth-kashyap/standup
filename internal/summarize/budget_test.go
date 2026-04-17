package summarize

import (
	"strings"
	"testing"
	"time"
)

func TestTrimForBudget_UnderBudgetUnchanged(t *testing.T) {
	in := RepoInput{
		Name: "small", Branch: "main",
		Commits: []CommitInput{
			{Hash: "abc", Subject: "small", Timestamp: time.Now(), Diff: "short diff"},
		},
	}
	got := TrimForBudget(in, 10000)
	if got.Commits[0].Diff == "" {
		t.Errorf("diff should be preserved when under budget")
	}
	if got.Commits[0].Truncated {
		t.Errorf("truncated flag should not be set")
	}
}

func TestTrimForBudget_DropsOldestFirst(t *testing.T) {
	now := time.Now()
	bigDiff := strings.Repeat("x", 3000) // ~1000 tokens each at 3 chars/token
	in := RepoInput{
		Name: "r",
		Commits: []CommitInput{
			{Hash: "newest", Subject: "s", Timestamp: now, Diff: bigDiff},
			{Hash: "middle", Subject: "s", Timestamp: now.Add(-time.Hour), Diff: bigDiff},
			{Hash: "oldest", Subject: "s", Timestamp: now.Add(-2 * time.Hour), Diff: bigDiff},
		},
	}
	// Budget allows one diff only (~1000 tokens + overhead).
	got := TrimForBudget(in, 1200)

	// Newest should keep its diff; oldest should be dropped first.
	if got.Commits[0].Diff == "" {
		t.Errorf("newest commit diff should be preserved, got empty")
	}
	if got.Commits[2].Diff != "" {
		t.Errorf("oldest commit diff should be dropped first, got non-empty")
	}
	if !got.Commits[2].Truncated {
		t.Errorf("oldest commit should be flagged truncated")
	}
}

func TestTrimForBudget_ZeroBudgetMeansUnlimited(t *testing.T) {
	in := RepoInput{
		Name:    "r",
		Commits: []CommitInput{{Hash: "a", Subject: "s", Diff: strings.Repeat("x", 10000)}},
	}
	got := TrimForBudget(in, 0)
	if got.Commits[0].Diff == "" {
		t.Errorf("zero budget should leave diffs intact")
	}
}

func TestTrimForBudget_DoesNotMutateInput(t *testing.T) {
	bigDiff := strings.Repeat("x", 3000)
	in := RepoInput{
		Name:    "r",
		Commits: []CommitInput{{Hash: "a", Subject: "s", Diff: bigDiff}},
	}
	_ = TrimForBudget(in, 100)
	if in.Commits[0].Diff == "" {
		t.Errorf("TrimForBudget mutated the caller's RepoInput")
	}
}
