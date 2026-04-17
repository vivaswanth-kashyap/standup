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
	"gopkg.in/yaml.v3"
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

	cfg := config.Config{
		WatchedPaths: paths,
		Author:       authorInput,
		Days:         days,
	}
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}

	fmt.Fprintf(out, "\nWrote %s\n", path)
	return nil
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
