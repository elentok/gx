package history

import (
	"os"
	"path/filepath"
	"strings"
)

// The operations OperationInProgress reports.
const (
	OpRebase = "rebase"
	OpMerge  = "merge"
	OpBisect = "bisect"
)

// OperationInProgress reports the operation the worktree with git dir gitDir is
// stopped in, or "". fromBranch is the branch a rebase or bisect detached HEAD
// from, empty for a merge and when it started on a detached HEAD.
func OperationInProgress(gitDir string) (op, fromBranch string) {
	// rebase-apply is the other rebase backend.
	for _, state := range []string{"rebase-merge", "rebase-apply"} {
		if exists(filepath.Join(gitDir, state)) {
			name, _ := strings.CutPrefix(readLine(filepath.Join(gitDir, state, "head-name")), "refs/heads/")
			if name == "detached HEAD" {
				name = ""
			}
			return OpRebase, name
		}
	}
	if exists(filepath.Join(gitDir, "MERGE_HEAD")) {
		return OpMerge, ""
	}
	if exists(filepath.Join(gitDir, "BISECT_LOG")) {
		// BISECT_START holds a commit id when HEAD was detached.
		start := readLine(filepath.Join(gitDir, "BISECT_START"))
		if isObjectID(start) {
			start = ""
		}
		return OpBisect, start
	}
	return "", ""
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func readLine(path string) string {
	data, _ := os.ReadFile(path)
	return strings.TrimSpace(string(data))
}

func isObjectID(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}
