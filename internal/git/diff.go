package git

import "strings"

// FetchDiff returns a unified diff for a single commit, truncated to lineCap
// lines. The bool is true when truncation occurred. Uses the package-level
// runner so tests can substitute a fake.
//
// The diff is produced via `git show --format= --no-color --unified=3 <hash>`,
// which omits the commit metadata header (we already have it) and emits plain
// ASCII without color codes.
func FetchDiff(repoPath, hash string, lineCap int) (string, bool, error) {
	out, err := runner(repoPath, "show", "--format=", "--no-color", "--unified=3", hash)
	if err != nil {
		return "", false, err
	}
	if lineCap <= 0 {
		return out, false, nil
	}
	lines := strings.Split(out, "\n")
	if len(lines) <= lineCap {
		return out, false, nil
	}
	return strings.Join(lines[:lineCap], "\n") + "\n… [truncated]", true, nil
}
