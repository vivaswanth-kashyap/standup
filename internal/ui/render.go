// Package ui renders standup reports for the terminal using lipgloss.
package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/vivaswanth-kashyap/standup/internal/git"
)

// Adaptive colors: the first value is used on light terminals, the second on
// dark. Picked so contrast stays readable on both without looking washed out.
var (
	accent    = lipgloss.AdaptiveColor{Light: "#6C3FD8", Dark: "#B39DFF"} // repo name
	branchCol = lipgloss.AdaptiveColor{Light: "#0B7A75", Dark: "#5EEAD4"} // branch
	bulletCol = lipgloss.AdaptiveColor{Light: "#B45309", Dark: "#FBBF24"} // bullets
	timeCol   = lipgloss.AdaptiveColor{Light: "#525252", Dark: "#A3A3A3"} // timestamps
	msgCol    = lipgloss.AdaptiveColor{Light: "#171717", Dark: "#F5F5F5"} // commit message
	mutedCol  = lipgloss.AdaptiveColor{Light: "#737373", Dark: "#A3A3A3"} // summary / empty
)

var (
	repoStyle    = lipgloss.NewStyle().Bold(true).Foreground(accent)
	branchStyle  = lipgloss.NewStyle().Foreground(branchCol).Italic(true)
	bulletStyle  = lipgloss.NewStyle().Foreground(bulletCol)
	timeStyle    = lipgloss.NewStyle().Foreground(timeCol)
	messageStyle = lipgloss.NewStyle().Foreground(msgCol)
	summaryStyle = lipgloss.NewStyle().Foreground(mutedCol).Italic(true).MarginTop(1)
	emptyStyle   = lipgloss.NewStyle().Foreground(mutedCol).Italic(true).Padding(1, 2)
)

// Render returns the full report as a string ready to print.
// `now` is injected to keep relative-time formatting deterministic in tests.
func Render(repos []git.Repo, now time.Time) string {
	total := 0
	for _, r := range repos {
		total += len(r.Commits)
	}

	if total == 0 {
		return emptyStyle.Render("No commits found in the given range. Enjoy the quiet. ☕")
	}

	var b strings.Builder
	for i, r := range repos {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(renderRepo(r, now))
		b.WriteString("\n")
	}

	summary := fmt.Sprintf("%d %s, %d %s",
		len(repos), plural(len(repos), "repo", "repos"),
		total, plural(total, "commit", "commits"),
	)
	b.WriteString(summaryStyle.Render(summary))
	return b.String()
}

func renderRepo(r git.Repo, now time.Time) string {
	header := repoStyle.Render(sanitize(r.Name))
	if r.Branch != "" {
		header += " " + branchStyle.Render("("+sanitize(r.Branch)+")")
	}

	lines := []string{header}
	for _, c := range r.Commits {
		bullet := bulletStyle.Render("•")
		rel := timeStyle.Render("[" + relativeTime(c.Timestamp, now) + "]")
		msg := messageStyle.Render(sanitize(c.Message))
		lines = append(lines, fmt.Sprintf("  %s %s %s", bullet, rel, msg))
	}
	return strings.Join(lines, "\n")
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
