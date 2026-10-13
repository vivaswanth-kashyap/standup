package standup

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/vivaswanth-kashyap/standup/internal/git"
)

func TestBuildReports_FailedDiffWarning(t *testing.T) {
	now := time.Now()
	repos := []git.Repo{
		{Name: "one", Path: "/one", Commits: []git.Commit{{Hash: "aaa", Message: "first", Timestamp: now}}},
		{Name: "two", Path: "/two", Commits: []git.Commit{{Hash: "bbb", Message: "second", Timestamp: now}}},
	}

	// The fake succeeds on the first call and fails on the second.
	calls := 0
	fetch := func(_, hash string, _ int) (string, bool, error) {
		calls++
		if calls == 2 {
			return "", false, errors.New("git show: bad object")
		}
		return "diff for " + hash, false, nil
	}

	inputs, failed := buildInputs(repos, map[string]string{}, true, 200, fetch)

	if failed != 1 {
		t.Errorf("failed = %d, want 1", failed)
	}
	if got := inputs[0].Commits[0].Diff; got != "diff for aaa" {
		t.Errorf("first repo diff = %q, want it kept", got)
	}
	if got := inputs[1].Commits[0].Diff; got != "" {
		t.Errorf("second repo diff = %q, want empty after failure", got)
	}
	if got := inputs[1].Commits[0].Subject; got != "second" {
		t.Errorf("subject lost on diff failure: %q", got)
	}

	var stderr bytes.Buffer
	warnFailedDiffs(&stderr, failed)
	if want := "warning: 1 diffs failed to fetch\n"; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

func TestBuildInputs_NoWarningWhenDiffsOffOrSucceed(t *testing.T) {
	repos := []git.Repo{{Name: "r", Path: "/r", Commits: []git.Commit{{Hash: "a", Message: "m"}}}}
	failing := func(_, _ string, _ int) (string, bool, error) { return "", false, errors.New("boom") }

	// Diffs disabled: the fetcher must not be called, so nothing can fail.
	if _, failed := buildInputs(repos, nil, false, 200, failing); failed != 0 {
		t.Errorf("failed = %d with diffs disabled, want 0", failed)
	}

	var stderr bytes.Buffer
	warnFailedDiffs(&stderr, 0)
	if stderr.Len() != 0 {
		t.Errorf("expected no output for zero failures, got %q", stderr.String())
	}
}
