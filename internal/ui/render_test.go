package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaswanth-kashyap/standup/internal/git"
	"github.com/vivaswanth-kashyap/standup/internal/summarize"
)

func TestRender_Empty(t *testing.T) {
	out := Render(nil, time.Now())
	if !strings.Contains(out, "No commits found") {
		t.Errorf("expected friendly empty message, got %q", out)
	}
}

func TestRender_WithSummary(t *testing.T) {
	now := time.Date(2026, 4, 15, 12, 0, 0, 0, time.UTC)
	reports := []RepoReport{{
		Repo: git.Repo{
			Name: "standup", Branch: "main",
			Commits: []git.Commit{
				{Hash: "abc", Message: "add renderer", Timestamp: now.Add(-30 * time.Minute)},
			},
		},
		Summary: &summarize.Summary{
			Bullets:  []string{"Added the terminal renderer", "Wired cobra flags"},
			Provider: "ollama:qwen2.5:7b-instruct",
		},
	}}
	out := Render(reports, now)
	for _, want := range []string{"Added the terminal renderer", "Wired cobra flags", "add renderer", "▸"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n--- full output ---\n%s", want, out)
		}
	}
}

func TestRender_SummaryUnavailable(t *testing.T) {
	now := time.Date(2026, 4, 15, 12, 0, 0, 0, time.UTC)
	reports := []RepoReport{{
		Repo: git.Repo{
			Name: "standup", Branch: "main",
			Commits: []git.Commit{
				{Hash: "abc", Message: "add renderer", Timestamp: now.Add(-30 * time.Minute)},
			},
		},
		Err: summarize.ErrTimeout,
	}}
	out := Render(reports, now)
	if !strings.Contains(out, "summary unavailable") {
		t.Errorf("expected unavailable marker, got:\n%s", out)
	}
	if !strings.Contains(out, "timed out") {
		t.Errorf("expected human-readable reason, got:\n%s", out)
	}
}

func TestRender_DisabledNoMarker(t *testing.T) {
	// ErrDisabled should be silent — summaries are off, don't nag the user.
	now := time.Date(2026, 4, 15, 12, 0, 0, 0, time.UTC)
	reports := []RepoReport{{
		Repo: git.Repo{
			Name: "standup", Branch: "main",
			Commits: []git.Commit{
				{Hash: "abc", Message: "add renderer", Timestamp: now.Add(-30 * time.Minute)},
			},
		},
		Err: summarize.ErrDisabled,
	}}
	out := Render(reports, now)
	if strings.Contains(out, "summary unavailable") {
		t.Errorf("ErrDisabled should not produce a marker, got:\n%s", out)
	}
}

func TestRender_WithCommits(t *testing.T) {
	now := time.Date(2026, 4, 15, 12, 0, 0, 0, time.UTC)
	repos := []git.Repo{{
		Name:   "standup",
		Branch: "main",
		Commits: []git.Commit{
			{Hash: "abc", Message: "add renderer", Timestamp: now.Add(-30 * time.Minute)},
			{Hash: "def", Message: "fix typo", Timestamp: now.Add(-3 * time.Hour)},
		},
	}, {
		Name:   "other",
		Branch: "dev",
		Commits: []git.Commit{
			{Hash: "ghi", Message: "wip", Timestamp: now.Add(-2 * 24 * time.Hour)},
		},
	}}

	out := Render(FromRepos(repos), now)
	for _, want := range []string{
		"standup", "main", "add renderer", "30m ago",
		"fix typo", "3h ago",
		"other", "dev", "wip", "2d ago",
		"2 repos", "3 commits",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q\n--- full output ---\n%s", want, out)
		}
	}
}

func TestRender_SingularSummary(t *testing.T) {
	now := time.Date(2026, 4, 15, 12, 0, 0, 0, time.UTC)
	repos := []git.Repo{{
		Name: "solo", Branch: "main",
		Commits: []git.Commit{{Hash: "x", Message: "only", Timestamp: now.Add(-5 * time.Minute)}},
	}}
	out := Render(FromRepos(repos), now)
	if !strings.Contains(out, "1 repo, 1 commit") {
		t.Errorf("expected singular summary, got:\n%s", out)
	}
}

func TestRender_StripsEscapeSequences(t *testing.T) {
	now := time.Date(2026, 4, 15, 12, 0, 0, 0, time.UTC)
	repos := []git.Repo{{
		Name:   "evil\x1brepo",
		Branch: "main\r\nfake",
		Commits: []git.Commit{{
			Hash:      "x",
			Message:   "safe\x1b[2Jinjected\x07",
			Timestamp: now.Add(-5 * time.Minute),
		}},
	}}

	out := Render(FromRepos(repos), now)

	for _, banned := range []string{"\x1b", "\x07", "\r", "\n\nfake", "\x9b"} {
		if strings.Contains(out, banned) {
			t.Errorf("output still contains control byte %q\n--- full output ---\n%s", banned, out)
		}
	}
	for _, want := range []string{"evilrepo", "mainfake", "safe[2Jinjected"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing sanitized substring %q\n--- full output ---\n%s", want, out)
		}
	}
}

func TestRelativeTime(t *testing.T) {
	now := time.Date(2026, 4, 15, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		delta time.Duration
		want  string
	}{
		{10 * time.Second, "just now"},
		{5 * time.Minute, "5m ago"},
		{2 * time.Hour, "2h ago"},
		{3 * 24 * time.Hour, "3d ago"},
	}
	for _, c := range cases {
		got := relativeTime(now.Add(-c.delta), now)
		if got != c.want {
			t.Errorf("delta %v: got %q want %q", c.delta, got, c.want)
		}
	}
}
