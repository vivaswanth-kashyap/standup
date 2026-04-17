package standup

import (
	"bytes"
	"strings"
	"testing"

	"github.com/vivaswanth-kashyap/standup/internal/config"
)

func TestConsent_AlreadyConfirmed(t *testing.T) {
	cfg := &config.Config{Summarizer: config.SummarizerConfig{CloudDiffsConfirmed: true}}
	out := &bytes.Buffer{}
	got := ensureCloudDiffConsent(cfg, false, strings.NewReader(""), out, true, 3, "anthropic")
	if got != ConsentProceed {
		t.Errorf("expected ConsentProceed, got %v", got)
	}
	if out.Len() != 0 {
		t.Errorf("should not prompt when already confirmed; got output: %q", out.String())
	}
}

func TestConsent_FlagBypass(t *testing.T) {
	cfg := &config.Config{}
	out := &bytes.Buffer{}
	got := ensureCloudDiffConsent(cfg, true, strings.NewReader(""), out, false, 1, "anthropic")
	if got != ConsentProceed {
		t.Errorf("expected ConsentProceed with --allow-cloud-diffs, got %v", got)
	}
	if cfg.Summarizer.CloudDiffsConfirmed {
		t.Errorf("flag bypass should not persist consent")
	}
}

func TestConsent_EnvBypass(t *testing.T) {
	t.Setenv("STANDUP_ALLOW_CLOUD_DIFFS", "1")
	cfg := &config.Config{}
	out := &bytes.Buffer{}
	got := ensureCloudDiffConsent(cfg, false, strings.NewReader(""), out, false, 1, "anthropic")
	if got != ConsentProceed {
		t.Errorf("expected ConsentProceed with env bypass, got %v", got)
	}
}

func TestConsent_NonTTYDeclines(t *testing.T) {
	cfg := &config.Config{}
	out := &bytes.Buffer{}
	got := ensureCloudDiffConsent(cfg, false, strings.NewReader(""), out, false, 2, "anthropic")
	if got != ConsentStripDiffs {
		t.Errorf("expected ConsentStripDiffs when non-TTY, got %v", got)
	}
	if !strings.Contains(out.String(), "not a TTY") {
		t.Errorf("expected CI pointer in message, got %q", out.String())
	}
}

func TestConsent_TTYYes(t *testing.T) {
	cfg := &config.Config{}
	// Point Save's DefaultPath at a throwaway HOME so we don't scribble on the user.
	t.Setenv("HOME", t.TempDir())
	out := &bytes.Buffer{}
	got := ensureCloudDiffConsent(cfg, false, strings.NewReader("y\n"), out, true, 3, "anthropic")
	if got != ConsentProceed {
		t.Errorf("expected ConsentProceed on 'y', got %v", got)
	}
	if !cfg.Summarizer.CloudDiffsConfirmed {
		t.Errorf("consent should have been persisted to cfg")
	}
	if !strings.Contains(out.String(), "will send source code") {
		t.Errorf("expected privacy warning, got %q", out.String())
	}
}

func TestConsent_TTYNo(t *testing.T) {
	cfg := &config.Config{}
	out := &bytes.Buffer{}
	got := ensureCloudDiffConsent(cfg, false, strings.NewReader("n\n"), out, true, 1, "anthropic")
	if got != ConsentStripDiffs {
		t.Errorf("expected ConsentStripDiffs on 'n', got %v", got)
	}
	if cfg.Summarizer.CloudDiffsConfirmed {
		t.Errorf("declining should not flip the persisted flag")
	}
}
