package git

import (
	"fmt"
	"strings"
	"testing"
)

func TestFetchDiff_ShorterThanCap(t *testing.T) {
	diff := "diff --git a/foo b/foo\n--- a/foo\n+++ b/foo\n@@ -1 +1 @@\n-old\n+new\n"
	withRunner(t, func(dir string, args ...string) (string, error) {
		if args[0] != "show" {
			t.Errorf("unexpected command: %v", args)
		}
		return diff, nil
	})

	got, truncated, err := FetchDiff("/path", "abc", 200)
	if err != nil {
		t.Fatalf("FetchDiff: %v", err)
	}
	if truncated {
		t.Errorf("expected not truncated")
	}
	if got != diff {
		t.Errorf("diff mismatch:\ngot:  %q\nwant: %q", got, diff)
	}
}

func TestFetchDiff_LongerThanCap(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 500; i++ {
		fmt.Fprintf(&b, "line %d\n", i)
	}
	withRunner(t, func(dir string, args ...string) (string, error) { return b.String(), nil })

	got, truncated, err := FetchDiff("/path", "abc", 100)
	if err != nil {
		t.Fatalf("FetchDiff: %v", err)
	}
	if !truncated {
		t.Errorf("expected truncated flag to be set")
	}
	if !strings.HasSuffix(got, "… [truncated]") {
		t.Errorf("expected truncation marker at end, got:\n%s", got)
	}
	entries := strings.Split(got, "\n")
	if len(entries) != 101 {
		t.Errorf("expected 100 data lines + truncation marker = 101 entries, got %d", len(entries))
	}
	if !strings.Contains(entries[0], "line 0") {
		t.Errorf("first line should be data line 0, got %q", entries[0])
	}
}

func TestFetchDiff_EmptyDiffOnFileModeChange(t *testing.T) {
	// `git show` on a mode-only change can produce just the header with no hunks.
	out := "diff --git a/foo b/foo\nold mode 100644\nnew mode 100755\n"
	withRunner(t, func(dir string, args ...string) (string, error) { return out, nil })

	got, truncated, err := FetchDiff("/path", "abc", 200)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if truncated {
		t.Errorf("short output should not be flagged truncated")
	}
	if got != out {
		t.Errorf("unexpected content: %q", got)
	}
}

func TestFetchDiff_RunnerError(t *testing.T) {
	withRunner(t, func(dir string, args ...string) (string, error) {
		return "", fmt.Errorf("fatal: bad object abc")
	})
	_, _, err := FetchDiff("/path", "abc", 100)
	if err == nil {
		t.Fatalf("expected error from bad hash")
	}
}
