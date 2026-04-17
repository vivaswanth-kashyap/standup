package git

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// withRunner swaps the package runner for the duration of a test.
func withRunner(t *testing.T, fake func(dir string, args ...string) (string, error)) {
	t.Helper()
	orig := runner
	runner = fake
	t.Cleanup(func() { runner = orig })
}

func TestFindRepos_DetectsNormalAndBare(t *testing.T) {
	root := t.TempDir()

	// normal repo: <root>/a/.git/
	if err := os.MkdirAll(filepath.Join(root, "a", ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	// nested non-repo dir beneath the normal repo should not be walked into.
	if err := os.MkdirAll(filepath.Join(root, "a", "src", "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	// bare repo: <root>/b.git/HEAD
	if err := os.MkdirAll(filepath.Join(root, "b.git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "b.git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// plain directory, not a repo
	if err := os.MkdirAll(filepath.Join(root, "c"), 0o755); err != nil {
		t.Fatal(err)
	}

	repos, err := FindRepos(root)
	if err != nil {
		t.Fatalf("FindRepos: %v", err)
	}

	want := map[string]bool{
		filepath.Join(root, "a"):     true,
		filepath.Join(root, "b.git"): true,
	}
	if len(repos) != len(want) {
		t.Fatalf("got %v, want %v", repos, want)
	}
	for _, r := range repos {
		if !want[r] {
			t.Errorf("unexpected repo: %s", r)
		}
	}
}

func TestFindRepos_EmptyRoot(t *testing.T) {
	root := t.TempDir()
	repos, err := FindRepos(root)
	if err != nil {
		t.Fatalf("FindRepos: %v", err)
	}
	if len(repos) != 0 {
		t.Errorf("expected no repos, got %v", repos)
	}
}

func TestCollectCommits_HappyPath(t *testing.T) {
	root := t.TempDir()
	repoPath := filepath.Join(root, "proj")
	if err := os.MkdirAll(filepath.Join(repoPath, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	const sep = "\x1f"
	const rec = "\x1e"
	ts1 := "2026-04-14T10:00:00+00:00"
	ts2 := "2026-04-15T09:30:00+00:00"

	withRunner(t, func(dir string, args ...string) (string, error) {
		if dir != repoPath {
			t.Errorf("unexpected dir: %s", dir)
		}
		switch args[0] {
		case "rev-parse":
			return "main\n", nil
		case "log":
			return strings.Join([]string{
				"abc123" + sep + "fix bug" + sep + ts1 + rec,
				"def456" + sep + "add feature" + sep + ts2 + rec,
			}, ""), nil
		}
		return "", fmt.Errorf("unexpected args: %v", args)
	})

	repos, err := CollectCommits(root, "me@example.com", 7)
	if err != nil {
		t.Fatalf("CollectCommits: %v", err)
	}
	if len(repos) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(repos))
	}
	r := repos[0]
	if r.Name != "proj" || r.Branch != "main" {
		t.Errorf("repo meta wrong: %+v", r)
	}
	if len(r.Commits) != 2 {
		t.Fatalf("expected 2 commits, got %d", len(r.Commits))
	}
	if r.Commits[0].Hash != "abc123" || r.Commits[0].Message != "fix bug" {
		t.Errorf("commit[0] wrong: %+v", r.Commits[0])
	}
	want, _ := time.Parse(time.RFC3339, ts2)
	if !r.Commits[1].Timestamp.Equal(want) {
		t.Errorf("commit[1] ts got %v want %v", r.Commits[1].Timestamp, want)
	}
}

func TestCollectCommits_NoCommitsInRange(t *testing.T) {
	root := t.TempDir()
	repoPath := filepath.Join(root, "proj")
	if err := os.MkdirAll(filepath.Join(repoPath, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	withRunner(t, func(dir string, args ...string) (string, error) {
		if args[0] == "rev-parse" {
			return "main\n", nil
		}
		return "", nil // empty log
	})

	repos, err := CollectCommits(root, "me@example.com", 1)
	if err != nil {
		t.Fatalf("CollectCommits: %v", err)
	}
	if len(repos) != 0 {
		t.Errorf("expected repo to be filtered out, got %v", repos)
	}
}

func TestCollectCommits_NotAGitRepoIsSkipped(t *testing.T) {
	root := t.TempDir()
	// Create a repo-looking directory, but the runner will fail — e.g. corrupted repo.
	repoPath := filepath.Join(root, "broken")
	if err := os.MkdirAll(filepath.Join(repoPath, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	withRunner(t, func(dir string, args ...string) (string, error) {
		return "", fmt.Errorf("fatal: not a git repository")
	})

	repos, err := CollectCommits(root, "me@example.com", 1)
	if err != nil {
		t.Fatalf("CollectCommits should not propagate per-repo errors: %v", err)
	}
	if len(repos) != 0 {
		t.Errorf("expected failed repo to be skipped, got %v", repos)
	}
}

func TestCollectCommits_BareRepo(t *testing.T) {
	root := t.TempDir()
	bare := filepath.Join(root, "x.git")
	if err := os.MkdirAll(bare, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bare, "HEAD"), []byte("ref: refs/heads/main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	const sep = "\x1f"
	const rec = "\x1e"
	ts := "2026-04-15T09:30:00+00:00"

	withRunner(t, func(dir string, args ...string) (string, error) {
		switch args[0] {
		case "rev-parse":
			// bare repos often return "HEAD" rather than a branch name
			return "HEAD\n", nil
		case "log":
			return "aaa" + sep + "bare commit" + sep + ts + rec, nil
		}
		return "", nil
	})

	repos, err := CollectCommits(root, "me@example.com", 1)
	if err != nil {
		t.Fatalf("CollectCommits: %v", err)
	}
	if len(repos) != 1 {
		t.Fatalf("expected 1 bare repo, got %d", len(repos))
	}
	if repos[0].Branch != "HEAD" {
		t.Errorf("bare branch got %q want HEAD", repos[0].Branch)
	}
}
