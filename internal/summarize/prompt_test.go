package summarize

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestParseBullets_HappyPath(t *testing.T) {
	raw := `- Added renderer
- Fixed typo
- Wired flags`
	got, err := parseBullets(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"Added renderer", "Fixed typo", "Wired flags"}
	if len(got) != len(want) {
		t.Fatalf("want %d bullets, got %d: %v", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bullet %d: want %q got %q", i, want[i], got[i])
		}
	}
}

func TestParseBullets_StripsGlyphsAndWhitespace(t *testing.T) {
	raw := "* Alpha\n  • Beta\n   -   Gamma"
	got, _ := parseBullets(raw)
	if len(got) != 3 {
		t.Fatalf("expected 3 bullets, got %v", got)
	}
	for i, w := range []string{"Alpha", "Beta", "Gamma"} {
		if got[i] != w {
			t.Errorf("bullet %d: want %q got %q", i, w, got[i])
		}
	}
}

func TestParseBullets_DropsLongLines(t *testing.T) {
	long := strings.Repeat("x", 201)
	raw := "- Short bullet\n- " + long + "\n- Another short"
	got, _ := parseBullets(raw)
	if len(got) != 2 {
		t.Fatalf("expected 2 bullets after drop, got %v", got)
	}
	if got[1] != "Another short" {
		t.Errorf("long line was not dropped: %v", got)
	}
}

func TestParseBullets_Caps4(t *testing.T) {
	raw := "- one\n- two\n- three\n- four\n- five\n- six"
	got, _ := parseBullets(raw)
	if len(got) != 4 {
		t.Fatalf("expected cap of 4, got %d: %v", len(got), got)
	}
}

func TestParseBullets_EmptyReturnsErrParseFailed(t *testing.T) {
	_, err := parseBullets("")
	if !errors.Is(err, ErrParseFailed) {
		t.Fatalf("expected ErrParseFailed, got %v", err)
	}
}

func TestRenderUserPrompt_SubjectsOnly(t *testing.T) {
	now := time.Date(2026, 4, 17, 12, 0, 0, 0, time.UTC)
	in := RepoInput{
		Name:   "standup",
		Branch: "main",
		Commits: []CommitInput{
			{Hash: "abc1234def", Subject: "add renderer", Timestamp: now.Add(-30 * time.Minute)},
			{Hash: "fff5678", Subject: "fix typo", Timestamp: now.Add(-3 * time.Hour)},
		},
	}
	got := renderUserPrompt(in, now)
	for _, want := range []string{
		"Repo: standup (branch: main)",
		"Commits (2):",
		"abc1234 add renderer",
		"fff5678 fix typo",
		"30m ago",
		"3h ago",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("prompt missing %q\n--- prompt ---\n%s", want, got)
		}
	}
	if strings.Contains(got, "Diffs:") {
		t.Errorf("subjects-only prompt should not include a Diffs section:\n%s", got)
	}
}
