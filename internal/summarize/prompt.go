package summarize

import (
	"fmt"
	"strings"
	"time"
)

// systemPrompt is the fixed instruction block sent as the system message to
// every provider. Kept const so tests can snapshot it; drift here is a
// behavior change and should be deliberate.
const systemPrompt = `You are writing one entry in a developer's daily standup.
Summarize the work below as 2 to 4 short bullet points.
Rules:
- Use past tense ("Added...", "Fixed...", "Refactored...").
- Each bullet is one line, under 100 characters, no trailing period.
- No preamble, no conclusion, no markdown headers. Only bullets starting with "- ".
- Group related commits; don't restate every hash.
- If diffs are shown, describe the behavior change, not the line count.
- Never invent features not evidenced by the commits or diffs.`

// renderUserPrompt builds the per-repo user-message body from a RepoInput.
// Subjects are always included; per-commit diffs are included when set on
// CommitInput and fenced with short-hash separators.
func renderUserPrompt(in RepoInput, now time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Repo: %s", in.Name)
	if in.Branch != "" {
		fmt.Fprintf(&b, " (branch: %s)", in.Branch)
	}
	fmt.Fprintf(&b, "\nCommits (%d):\n", len(in.Commits))
	for _, c := range in.Commits {
		fmt.Fprintf(&b, "- %s %s  [%s]\n", shortHash(c.Hash), c.Subject, relative(c.Timestamp, now))
	}

	hasDiffs := false
	for _, c := range in.Commits {
		if c.Diff != "" {
			hasDiffs = true
			break
		}
	}
	if !hasDiffs {
		return b.String()
	}

	b.WriteString("\nDiffs:\n")
	for _, c := range in.Commits {
		if c.Diff == "" {
			if c.Truncated {
				fmt.Fprintf(&b, "--- %s --- (diff omitted, context budget)\n", shortHash(c.Hash))
			}
			continue
		}
		fmt.Fprintf(&b, "--- %s ---\n%s\n", shortHash(c.Hash), c.Diff)
	}
	return b.String()
}

// parseBullets is lenient: leading `-`, `*`, or `•` stripped; whitespace trimmed;
// lines longer than 200 runes dropped as model-going-off-script; capped at 4.
// Returns ErrParseFailed if zero bullets survive.
func parseBullets(raw string) ([]string, error) {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		line = strings.TrimLeft(line, "-*• \t")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if len([]rune(line)) > 200 {
			continue
		}
		out = append(out, line)
		if len(out) >= 4 {
			break
		}
	}
	if len(out) == 0 {
		return nil, ErrParseFailed
	}
	return out, nil
}

func shortHash(h string) string {
	if len(h) > 7 {
		return h[:7]
	}
	return h
}

func relative(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}
