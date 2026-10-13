package standup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/vivaswanth-kashyap/standup/internal/config"
	"github.com/vivaswanth-kashyap/standup/internal/git"
	"github.com/vivaswanth-kashyap/standup/internal/summarize"
	"github.com/vivaswanth-kashyap/standup/internal/ui"
)

var (
	days             int
	path             string
	author           string
	summarizeFlag    bool
	summarizerFlag   string
	allowCloudDiffs  bool
	formatFlag       string
)

// Build metadata injected via -ldflags at release time.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

var rootCmd = &cobra.Command{
	Use:     "standup",
	Short:   "Generate a standup report from your git activity",
	Version: fmt.Sprintf("%s (commit %s, built %s)", version, commit, date),
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}

		// Resolve effective settings: explicit flags > config > hard default.
		effDays := days
		if !cmd.Flags().Changed("days") && cfg.Days > 0 {
			effDays = cfg.Days
		}
		effAuthor := author
		if !cmd.Flags().Changed("author") && cfg.Author != "" {
			effAuthor = cfg.Author
		}
		var roots []string
		if cmd.Flags().Changed("path") {
			roots = []string{path}
		} else if len(cfg.WatchedPaths) > 0 {
			roots = cfg.WatchedPaths
		} else {
			roots = []string{path}
		}

		var repos []git.Repo
		repoPaths := make(map[string]string) // repo.Name+hash -> file path for diff lookup
		for _, root := range roots {
			found, err := git.CollectCommits(root, effAuthor, effDays)
			if err != nil {
				return fmt.Errorf("scanning %s: %w", root, err)
			}
			for _, r := range found {
				for _, c := range r.Commits {
					repoPaths[r.Name+c.Hash] = r.Path
				}
			}
			repos = append(repos, found...)
		}

		reports := buildReports(cmd, cfg, repos, repoPaths)
		now := time.Now()
		switch formatFlag {
		case "markdown":
			fmt.Print(ui.RenderMarkdown(reports, now))
		case "", "terminal":
			fmt.Println(ui.Render(reports, now))
		default:
			return fmt.Errorf("unknown --format %q (expected terminal|markdown)", formatFlag)
		}
		return nil
	},
}

// buildReports runs the summarizer (if enabled and configured) against each
// collected repo and returns a []ui.RepoReport ready to render. Summarization
// failure is never fatal — individual repo errors land on the RepoReport and
// the renderer shows a muted marker.
func buildReports(cmd *cobra.Command, cfg config.Config, repos []git.Repo, repoPaths map[string]string) []ui.RepoReport {
	if len(repos) == 0 {
		return nil
	}

	// Honor --no-summarize and --summarizer overrides.
	sumCfg := cfg.Summarizer
	if cmd.Flags().Changed("summarizer") {
		sumCfg.Provider = summarizerFlag
	}
	if cmd.Flags().Changed("summarize") && !summarizeFlag {
		sumCfg.Provider = "none"
	}

	// Gate cloud + diffs behind the one-time consent prompt.
	if isCloudProvider(sumCfg.Provider) && sumCfg.IncludeDiffs {
		decision := ensureCloudDiffConsent(&cfg, allowCloudDiffs, os.Stdin, os.Stderr, stdinIsTTY(), len(repos), sumCfg.Provider)
		if decision == ConsentStripDiffs {
			sumCfg.IncludeDiffs = false
		}
	}

	s, err := summarize.Build(sumCfg)
	if err != nil {
		if errors.Is(err, summarize.ErrDisabled) {
			return ui.FromRepos(repos)
		}
		reports := ui.FromRepos(repos)
		for i := range reports {
			reports[i].Err = err
		}
		return reports
	}

	diffCap := sumCfg.DiffLineCap
	if diffCap < 1 {
		diffCap = 200
	}

	inputs, failedDiffs := buildInputs(repos, repoPaths, sumCfg.IncludeDiffs, diffCap, git.FetchDiff)
	warnFailedDiffs(os.Stderr, failedDiffs)

	maxPar := sumCfg.MaxParallel
	if maxPar < 1 {
		maxPar = 3
	}
	timeoutSec := sumCfg.TimeoutSeconds
	if timeoutSec < 1 {
		timeoutSec = 45
	}

	fmt.Fprintf(os.Stderr, "Summarizing %d %s...\n", len(inputs), plural(len(inputs), "repo", "repos"))
	results := summarize.Run(cmd.Context(), s, inputs, maxPar, time.Duration(timeoutSec)*time.Second)

	reports := make([]ui.RepoReport, len(repos))
	for i, r := range repos {
		reports[i] = ui.RepoReport{Repo: r, Summary: results[i].Summary, Err: results[i].Err}
	}
	return reports
}

// diffFetcher matches git.FetchDiff; buildInputs takes it as a parameter so
// tests can substitute a fake.
type diffFetcher func(repoPath, hash string, lineCap int) (string, bool, error)

// buildInputs converts collected repos into summarizer inputs, attaching a
// per-commit diff when includeDiffs is set. A diff that fails to fetch is not
// fatal — that commit keeps its subject and just has no diff — but it is
// counted so the caller can tell the user diffs were missing.
func buildInputs(repos []git.Repo, repoPaths map[string]string, includeDiffs bool, diffCap int, fetch diffFetcher) ([]summarize.RepoInput, int) {
	failed := 0
	inputs := make([]summarize.RepoInput, len(repos))
	for i, r := range repos {
		commits := make([]summarize.CommitInput, len(r.Commits))
		for j, c := range r.Commits {
			ci := summarize.CommitInput{
				Hash:      c.Hash,
				Subject:   c.Message,
				Timestamp: c.Timestamp,
			}
			if includeDiffs {
				path := repoPaths[r.Name+c.Hash]
				if path == "" {
					path = r.Path
				}
				diff, truncated, err := fetch(path, c.Hash, diffCap)
				if err != nil {
					failed++
				} else {
					ci.Diff = diff
					ci.Truncated = truncated
				}
			}
			commits[j] = ci
		}
		inputs[i] = summarize.RepoInput{Name: r.Name, Branch: r.Branch, Commits: commits}
	}
	return inputs, failed
}

// warnFailedDiffs tells the user (on stderr, so piped output stays clean) that
// some diffs were left out of the summaries. It prints nothing for zero.
func warnFailedDiffs(w io.Writer, failed int) {
	if failed > 0 {
		fmt.Fprintf(w, "warning: %d diffs failed to fetch\n", failed)
	}
}

func plural(n int, singular, pluralForm string) string {
	if n == 1 {
		return singular
	}
	return pluralForm
}

// isCloudProvider returns true for providers that send prompt content to a
// remote service. Used to decide whether the cloud-diff consent gate applies.
func isCloudProvider(p string) bool {
	return p == "anthropic"
}

func Execute() {
	// Cancel the command context on Ctrl-C (SIGINT) or SIGTERM so in-flight
	// summaries stop instead of running to their timeout.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := rootCmd.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = "."
	}
	rootCmd.Flags().IntVar(&days, "days", 1, "number of days to look back")
	rootCmd.Flags().StringVar(&path, "path", cwd, "repository path to scan")
	rootCmd.Flags().StringVar(&author, "author", git.DefaultAuthor(), "git author email to filter commits by")
	rootCmd.Flags().BoolVar(&summarizeFlag, "summarize", true, "enable LLM summaries (requires config.summarizer.provider)")
	rootCmd.Flags().StringVar(&summarizerFlag, "summarizer", "", "override provider: ollama|anthropic|none")
	rootCmd.Flags().BoolVar(&allowCloudDiffs, "allow-cloud-diffs", false, "skip the one-time cloud-diff consent prompt (CI)")
	rootCmd.Flags().StringVar(&formatFlag, "format", "terminal", "output format: terminal|markdown")
}

// stdinIsTTY reports whether stdin is attached to a terminal (vs a pipe or file).
// Used by the consent flow to decide whether to prompt interactively.
func stdinIsTTY() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
