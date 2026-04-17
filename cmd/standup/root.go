package standup

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
	"github.com/vivaswanth-kashyap/standup/internal/config"
	"github.com/vivaswanth-kashyap/standup/internal/git"
	"github.com/vivaswanth-kashyap/standup/internal/ui"
)

var (
	days   int
	path   string
	author string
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
		for _, root := range roots {
			found, err := git.CollectCommits(root, effAuthor, effDays)
			if err != nil {
				return fmt.Errorf("scanning %s: %w", root, err)
			}
			repos = append(repos, found...)
		}

		fmt.Println(ui.Render(repos, time.Now()))
		return nil
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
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
}
