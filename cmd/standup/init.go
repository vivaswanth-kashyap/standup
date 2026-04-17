package standup

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/vivaswanth-kashyap/standup/internal/config"
	"github.com/vivaswanth-kashyap/standup/internal/git"
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Create a default .standup.yaml in your home directory",
	RunE: func(cmd *cobra.Command, args []string) error {
		return runInit(os.Stdin, os.Stdout)
	},
}

func init() {
	rootCmd.AddCommand(initCmd)
}

func runInit(in *os.File, out *os.File) error {
	path, err := config.DefaultPath()
	if err != nil {
		return err
	}

	if _, err := os.Stat(path); err == nil {
		fmt.Fprintf(out, "%s already exists. Overwrite? [y/N] ", path)
		if !readYes(in) {
			fmt.Fprintln(out, "Aborted.")
			return nil
		}
	}

	reader := bufio.NewReader(in)

	fmt.Fprintln(out, "Let's set up your standup config.")
	fmt.Fprintln(out, "")

	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("determining current directory: %w", err)
	}
	pathsInput := prompt(out, reader,
		fmt.Sprintf("Paths to watch (comma-separated) [%s]: ", cwd))
	var paths []string
	if pathsInput == "" {
		paths = []string{cwd}
	} else {
		for _, p := range strings.Split(pathsInput, ",") {
			if p = strings.TrimSpace(p); p != "" {
				paths = append(paths, p)
			}
		}
	}

	defaultAuth := git.DefaultAuthor()
	authorInput := prompt(out, reader, fmt.Sprintf("Git author email [%s]: ", defaultAuth))
	if authorInput == "" {
		authorInput = defaultAuth
	}

	daysInput := prompt(out, reader, "Default days to look back [1]: ")
	days := 1
	if daysInput != "" {
		n, err := strconv.Atoi(daysInput)
		if err != nil || n < 1 {
			return fmt.Errorf("invalid days value: %q", daysInput)
		}
		days = n
	}

	sumCfg := promptSummarizer(out, reader)

	cfg := config.Config{
		WatchedPaths: paths,
		Author:       authorInput,
		Days:         days,
		Summarizer:   sumCfg,
	}
	if err := config.Save(cfg); err != nil {
		return err
	}

	fmt.Fprintf(out, "\nWrote %s\n", path)
	return nil
}

// promptSummarizer walks the user through configuring the optional LLM-backed
// summary feature. Empty provider leaves the block off (feature disabled).
func promptSummarizer(out *os.File, reader *bufio.Reader) config.SummarizerConfig {
	fmt.Fprintln(out, "")
	providerInput := prompt(out, reader, "LLM summaries? (ollama/anthropic/none) [none]: ")
	provider := strings.ToLower(strings.TrimSpace(providerInput))
	if provider == "" || provider == "none" {
		return config.SummarizerConfig{}
	}

	sc := config.SummarizerConfig{Provider: provider}

	switch provider {
	case "ollama":
		defaultModel := "qwen2.5:7b-instruct"
		modelInput := prompt(out, reader, fmt.Sprintf("Model [%s]: ", defaultModel))
		if modelInput == "" {
			sc.Model = defaultModel
		} else {
			sc.Model = modelInput
		}
		sc.Endpoint = "http://localhost:11434"
	case "anthropic":
		defaultModel := "claude-haiku-4-5-20251001"
		modelInput := prompt(out, reader, fmt.Sprintf("Model [%s]: ", defaultModel))
		if modelInput == "" {
			sc.Model = defaultModel
		} else {
			sc.Model = modelInput
		}
		keyEnv := prompt(out, reader, "API key env var [ANTHROPIC_API_KEY]: ")
		if keyEnv != "" {
			sc.APIKeyEnv = keyEnv
		}
		fmt.Fprintln(out, "Note: cloud summaries will ask once before sending diffs off-machine.")
	default:
		fmt.Fprintf(out, "Unknown provider %q — disabling summaries.\n", provider)
		return config.SummarizerConfig{}
	}

	diffsInput := prompt(out, reader, "Include diffs in the prompt? (y/N) [y]: ")
	diffs := strings.ToLower(strings.TrimSpace(diffsInput))
	sc.IncludeDiffs = diffs == "" || diffs == "y" || diffs == "yes"

	return sc
}

func prompt(out *os.File, r *bufio.Reader, label string) string {
	fmt.Fprint(out, label)
	line, _ := r.ReadString('\n')
	return strings.TrimSpace(line)
}

func readYes(in *os.File) bool {
	r := bufio.NewReader(in)
	line, _ := r.ReadString('\n')
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes"
}
