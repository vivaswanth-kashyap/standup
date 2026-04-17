package git

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Commit struct {
	Hash      string
	Message   string
	Timestamp time.Time
}

type Repo struct {
	Name    string
	Path    string
	Branch  string
	Commits []Commit
}

// runner executes a git command in the given working directory and returns stdout.
// It is a package variable so tests can substitute a fake implementation.
var runner = func(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", err
	}
	return string(out), nil
}

// DefaultAuthor returns the current user's git email via `git config user.email`.
// Returns an empty string if git isn't available or no email is configured.
func DefaultAuthor() string {
	out, err := exec.Command("git", "config", "user.email").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// FindRepos walks root and returns the paths of every git repository it finds.
// A directory is treated as a repo if it contains a .git entry (file or dir).
// Bare repos (directories ending in .git that contain HEAD) are also detected.
// Once a repo is found, its subtree is not descended into.
func FindRepos(root string) ([]string, error) {
	var repos []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		if isGitDir(path) {
			repos = append(repos, path)
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return repos, nil
}

func isGitDir(path string) bool {
	if _, err := os.Stat(filepath.Join(path, ".git")); err == nil {
		return true
	}
	// bare repo heuristic: directory ends in .git and has a HEAD file.
	if strings.HasSuffix(path, ".git") {
		if _, err := os.Stat(filepath.Join(path, "HEAD")); err == nil {
			return true
		}
	}
	return false
}

// CollectCommits returns commits authored by `author` in the last `days` days
// across every repository under `root`. Repos with no matching commits are
// omitted. The caller gets repo metadata plus the commit list.
func CollectCommits(root, author string, days int) ([]Repo, error) {
	paths, err := FindRepos(root)
	if err != nil {
		return nil, err
	}

	since := fmt.Sprintf("%d.days.ago", days)
	var out []Repo
	for _, p := range paths {
		repo, err := commitsFor(p, author, since)
		if err != nil {
			// Skip unreadable or non-repo paths but keep going.
			continue
		}
		if len(repo.Commits) == 0 {
			continue
		}
		out = append(out, repo)
	}
	return out, nil
}

func commitsFor(path, author, since string) (Repo, error) {
	repo := Repo{
		Name: filepath.Base(path),
		Path: path,
	}

	branchOut, err := runner(path, "rev-parse", "--abbrev-ref", "HEAD")
	if err != nil {
		return repo, err
	}
	repo.Branch = strings.TrimSpace(branchOut)

	const sep = "\x1f"
	const rec = "\x1e"
	format := strings.Join([]string{"%H", "%s", "%cI"}, sep)

	logOut, err := runner(path,
		"log",
		"--all",
		"--no-merges",
		"--author="+author,
		"--since="+since,
		"--pretty=format:"+format+rec,
	)
	if err != nil {
		return repo, err
	}

	logOut = strings.TrimSpace(logOut)
	if logOut == "" {
		return repo, nil
	}

	for _, line := range strings.Split(logOut, rec) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, sep, 3)
		if len(parts) != 3 {
			continue
		}
		ts, err := time.Parse(time.RFC3339, parts[2])
		if err != nil {
			continue
		}
		repo.Commits = append(repo.Commits, Commit{
			Hash:      parts[0],
			Message:   parts[1],
			Timestamp: ts,
		})
	}
	return repo, nil
}
