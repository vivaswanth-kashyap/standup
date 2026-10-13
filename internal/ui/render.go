// Package ui renders standup reports for the terminal using lipgloss.
package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/vivaswanth-kashyap/standup/internal/git"
	"github.com/vivaswanth-kashyap/standup/internal/summarize"
)

// Adaptive colors: the first value is used on light terminals, the second on
// dark. Picked so contrast stays readable on both without looking washed out.
var (
	accent     = lipgloss.AdaptiveColor{Light: "#6C3FD8", Dark: "#B39DFF"} // repo name
	branchCol  = lipgloss.AdaptiveColor{Light: "#0B7A75", Dark: "#5EEAD4"} // branch
	bulletCol  = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FBBF24"} // bullets
	timeCol    = lipgloss.AdaptiveColor{Light: "#525252", Dark: "#A3A3A3"} // timestamps
	msgCol     = lipgloss.AdaptiveColor{Light: "#171717", Dark: "#F5F5F5"} // commit message
	mutedCol   = lipgloss.AdaptiveColor{Light: "#737373", Dark: "#A3A3A3"} // summary / empty
	summaryCol = lipgloss.AdaptiveColor{Light: "#1E40AF", Dark: "#93C5FD"} // summary bullets
)

var (
	repoStyle     = lipgloss.NewStyle().Bold(true).Foreground(accent)
	branchStyle   = lipgloss.NewStyle().Foreground(branchCol).Italic(true)
	bulletStyle   = lipgloss.NewStyle().Foreground(bulletCol)
	timeStyle     = lipgloss.NewStyle().Foreground(timeCol)
	messageStyle  = lipgloss.NewStyle().Foreground(msgCol)
	summaryStyle  = lipgloss.NewStyle().Foreground(mutedCol).Italic(true).MarginTop(1)
	summaryBullet = lipgloss.NewStyle().Foreground(summaryCol).Bold(true)
	summaryText   = lipgloss.NewStyle().Foreground(msgCol)
	unavailStyle  = lipgloss.NewStyle().Foreground(mutedCol).Italic(true)
	emptyStyle    = lipgloss.NewStyle().Foreground(mutedCol).Italic(true).Padding(1, 2)
)

// RepoReport pairs a collected repo with the LLM summarizer's output (or error).
// Callers pass a slice of these to Render; Summary may be nil and Err may be
// non-nil when summaries are disabled or failed.
type RepoReport struct {
	Repo    git.Repo
	Summary *summarize.Summary
	Err     error
}

// FromRepos is a convenience that wraps a []git.Repo as []RepoReport with no
// summaries attached — used when summarization is disabled.
func FromRepos(repos []git.Repo) []RepoReport {
	out := make([]RepoReport, len(repos))
	for i, r := range repos {
		out[i] = RepoReport{Repo: r}
	}
	return out
}

// Render returns the full report as a string ready to print.
// `now` is injected to keep relative-time formatting deterministic in tests.
func Render(reports []RepoReport, now time.Time) string {
	total := 0
	for _, rep := range reports {
		total += len(rep.Repo.Commits)
	}

	if total == 0 {
		return emptyStyle.Render("No commits found in the given range. Enjoy the quiet. ☕")
	}

	var b strings.Builder
	for i, rep := range reports {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(renderRepo(rep, now))
		b.WriteString("\n")
	}

	summary := fmt.Sprintf("%d %s, %d %s",
		len(reports), plural(len(reports), "repo", "repos"),
		total, plural(total, "commit", "commits"),
	)
	b.WriteString(summaryStyle.Render(summary))
	return b.String()
}

func renderRepo(rep RepoReport, now time.Time) string {
	r := rep.Repo
	header := repoStyle.Render(sanitize(r.Name))
	if r.Branch != "" {
		header += " " + branchStyle.Render("("+sanitize(r.Branch)+")")
	}

	lines := []string{header}

	// Summary block (if present): one styled bullet per line, above commits.
	if rep.Summary != nil {
		for _, bullet := range rep.Summary.Bullets {
			marker := summaryBullet.Render("▸")
			lines = append(lines, fmt.Sprintf("  %s %s", marker, summaryText.Render(sanitize(bullet))))
		}
	} else if rep.Err != nil && !errors.Is(rep.Err, summarize.ErrDisabled) {
		lines = append(lines, "  "+unavailStyle.Render("(summary unavailable: "+summaryErrorMessage(rep.Err)+")"))
	}

	for _, c := range r.Commits {
		bullet := bulletStyle.Render("•")
		rel := timeStyle.Render("[" + relativeTime(c.Timestamp, now) + "]")
		msg := messageStyle.Render(sanitize(c.Message))
		lines = append(lines, fmt.Sprintf("  %s %s %s", bullet, rel, msg))
	}
	return strings.Join(lines, "\n")
}

// summaryErrorMessage returns a terse human-readable reason for a failed summary.
// Sentinel errors get friendly text; everything else falls back to Error().
func summaryErrorMessage(err error) string {
	switch {
	case errors.Is(err, summarize.ErrProviderOffline):
		return err.Error()
	case errors.Is(err, summarize.ErrTimeout):
		return "timed out"
	case errors.Is(err, summarize.ErrParseFailed):
		return "could not parse model output"
	case errors.Is(err, summarize.ErrContextExceeded):
		return "context too large"
	default:
		return err.Error()
	}
}

// sanitize drops C0 control characters, DEL, and C1 controls so that terminal
// escape sequences embedded in commit/branch/repo names — which git allows
// without restriction — cannot redraw or spoof the user's terminal.
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			return -1
		}
		return r
	}, s)
}

func relativeTime(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < 0:
		return "in the future"
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return t.Format("Jan 2")
	}
}

func plural(n int, singular, pluralForm string) string {
	if n == 1 {
		return singular
	}
	return pluralForm
}
