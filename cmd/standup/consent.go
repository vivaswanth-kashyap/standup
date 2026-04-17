package standup

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/vivaswanth-kashyap/standup/internal/config"
)

// CloudDiffConsentDecision describes what the consent gate decided for this run.
type CloudDiffConsentDecision int

const (
	// ConsentProceed means the caller may send diffs to the cloud provider.
	ConsentProceed CloudDiffConsentDecision = iota
	// ConsentStripDiffs means the caller should drop diffs for this run only.
	// Subjects still go up; the one-time confirmation was not granted.
	ConsentStripDiffs
)

// ensureCloudDiffConsent decides whether it's OK to include diffs in a cloud
// provider's prompt. On first "yes" it persists cloud_diffs_confirmed=true to
// the config so subsequent runs skip the prompt.
//
// If stdin is not a TTY and no bypass flag/env is set, the caller gets
// ConsentStripDiffs so CI jobs never hang on a prompt.
func ensureCloudDiffConsent(cfg *config.Config, flagAllow bool, in io.Reader, out io.Writer, stdinIsTTY bool, repoCount int, provider string) CloudDiffConsentDecision {
	if cfg.Summarizer.CloudDiffsConfirmed {
		return ConsentProceed
	}
	if flagAllow || os.Getenv("STANDUP_ALLOW_CLOUD_DIFFS") == "1" {
		return ConsentProceed
	}
	if !stdinIsTTY {
		fmt.Fprintln(out, "cloud diffs declined (not a TTY; set STANDUP_ALLOW_CLOUD_DIFFS=1 or pass --allow-cloud-diffs for CI)")
		return ConsentStripDiffs
	}

	fmt.Fprintf(out, "Cloud summarization with diffs will send source code from %d %s to %s.\n",
		repoCount, pluralRepo(repoCount), provider)
	fmt.Fprint(out, "Continue and remember this choice? [y/N]: ")
	if !readYesFrom(in) {
		fmt.Fprintln(out, "Declined — proceeding with subjects only.")
		return ConsentStripDiffs
	}

	cfg.Summarizer.CloudDiffsConfirmed = true
	if err := config.Save(*cfg); err != nil {
		fmt.Fprintf(out, "warning: could not persist consent (%v); proceeding for this run only\n", err)
	}
	return ConsentProceed
}

// readYesFrom accepts y/yes (case-insensitive) as affirmative. Anything else is a no.
func readYesFrom(in io.Reader) bool {
	r := bufio.NewReader(in)
	line, _ := r.ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes"
}

func pluralRepo(n int) string {
	if n == 1 {
		return "repo"
	}
	return "repos"
}
