package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/vivaswanth-kashyap/standup/internal/git"
	"github.com/vivaswanth-kashyap/standup/internal/summarize"
)

func TestRenderMarkdown_Empty(t *testing.T) {
	got := RenderMarkdown(nil, time.Now())
	if !strings.Contains(got, "No commits found") {
		t.Errorf("expected friendly empty message, got %q", got)
	}
}

func TestRenderMarkdown_HappyPath(t *testing.T) {
	now := time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC)
	reports := []RepoReport{{
		Repo: git.Repo{
			Name: "standup", Branch: "main",
			Commits: []git.Commit{
				{Hash: "abc1234def", Message: "add renderer", Timestamp: now.Add(-30 * time.Minute)},
				{Hash: "fff5678", Message: "fix typo", Timestamp: now.Add(-3 * time.Hour)},
			},
		},
		Summary: &summarize.Summary{
			Bullets: []string{"Added terminal renderer", "Fixed a rendering typo"},
		},
	}}
	got := RenderMarkdown(reports, now)

	for _, want := range []string{
		"## Standup — 2026-04-17",
		"### standup (main)",
		"- Added terminal renderer",
		"- Fixed a rendering typo",
		"<details><summary>Commits</summary>",
		"`abc1234`",
		"add renderer",
		"30m ago",
		"1 repo, 2 commits",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("markdown output missing %q\n--- full output ---\n%s", want, got)
		}
	}
	// No ANSI in markdown.
	if strings.Contains(got, "\x1b[") {
		t.Errorf("markdown output contained ANSI escape bytes")
	}
}

func TestRenderMarkdown_SummaryUnavailable(t *testing.T) {
	now := time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC)
	reports := []RepoReport{{
		Repo: git.Repo{
			Name: "r", Branch: "main",
			Commits: []git.Commit{{Hash: "a", Message: "s", Timestamp: now}},
		},
		Err: summarize.ErrTimeout,
	}}
	got := RenderMarkdown(reports, now)
	if !strings.Contains(got, "(summary unavailable: timed out)") {
		t.Errorf("expected timeout marker, got:\n%s", got)
	}
}

func TestRenderMarkdown_DisabledSilent(t *testing.T) {
	now := time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC)
	reports := []RepoReport{{
		Repo: git.Repo{
			Name: "r", Branch: "main",
			Commits: []git.Commit{{Hash: "a", Message: "s", Timestamp: now}},
		},
		Err: summarize.ErrDisabled,
	}}
	got := RenderMarkdown(reports, now)
	if strings.Contains(got, "summary unavailable") {
		t.Errorf("ErrDisabled should be silent in markdown, got:\n%s", got)
	}
}

func TestRenderMarkdown_SanitizesControlBytes(t *testing.T) {
	now := time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC)
	reports := []RepoReport{{
		Repo: git.Repo{
			Name: "evil\x1brepo", Branch: "main\r\nfake",
			Commits: []git.Commit{{
				Hash: "a", Message: "safe\x1b[2Jhidden", Timestamp: now,
			}},
		},
	}}
	got := RenderMarkdown(reports, now)
	if strings.ContainsAny(got, "\x1b\r") {
		t.Errorf("markdown output leaked control bytes:\n%q", got)
	}
	if !strings.Contains(got, "evilrepo") {
		t.Errorf("visible text should remain after sanitize")
	}
}
