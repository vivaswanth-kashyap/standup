package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vivaswanth-kashyap/standup/internal/summarize"
)

// RenderMarkdown returns a plain-markdown version of the standup report,
// suitable for pasting into Slack, Notion, GitHub comments, or email.
// No ANSI styling. Structure mirrors the terminal renderer: summary bullets
// up top, commit bullets tucked inside a <details> block.
func RenderMarkdown(reports []RepoReport, now time.Time) string {
	total := 0
	for _, rep := range reports {
		total += len(rep.Repo.Commits)
	}
	if total == 0 {
		return "_No commits found in the given range. Enjoy the quiet._\n"
	}

	var b strings.Builder
	fmt.Fprintf(&b, "## Standup — %s\n\n", now.Format("2006-01-02"))

	for _, rep := range reports {
		r := rep.Repo
		header := "### " + sanitize(r.Name)
		if r.Branch != "" {
			header += " (" + sanitize(r.Branch) + ")"
		}
		fmt.Fprintf(&b, "%s\n\n", header)

		// Summary or fallback marker.
		if rep.Summary != nil {
			for _, bullet := range rep.Summary.Bullets {
				fmt.Fprintf(&b, "- %s\n", sanitize(bullet))
			}
			b.WriteString("\n")
		} else if rep.Err != nil && !errors.Is(rep.Err, summarize.ErrDisabled) {
			fmt.Fprintf(&b, "_(summary unavailable: %s)_\n\n", summaryErrorMessage(rep.Err))
		}

		// Commit list inside <details> — collapsed by default on GitHub/Notion;
		// plaintext fallback on Slack is still readable.
		b.WriteString("<details><summary>Commits</summary>\n\n")
		for _, c := range r.Commits {
			fmt.Fprintf(&b, "- `%s` %s — %s\n",
				shortHash(c.Hash),
				sanitize(c.Message),
				relativeTime(c.Timestamp, now),
			)
		}
		b.WriteString("\n</details>\n\n")
	}

	fmt.Fprintf(&b, "---\n%d %s, %d %s\n",
		len(reports), plural(len(reports), "repo", "repos"),
		total, plural(total, "commit", "commits"),
	)
	return b.String()
}

func shortHash(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}
