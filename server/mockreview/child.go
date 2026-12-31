package mockreview

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// ChildCommand is the hidden `gx mock` verb that runs Check for the
// server, in the build of the branch under review. Its name, arguments and
// result file join two gx versions: an installed server and a branch's build.
const ChildCommand = "review-check"

// ChildArgs are the gx arguments that check the epic at epicPath in worktree.
func ChildArgs(epicPath, worktree, resultFile string) []string {
	return []string{"mock", ChildCommand, epicPath, worktree, resultFile}
}

type storedResult struct {
	Outcome Outcome `json:"outcome"`
	Cause   string  `json:"cause,omitempty"`
	Open    bool    `json:"open,omitempty"`
}

// WriteResult stores r in the file at path, for ReadResult.
func WriteResult(path string, r Result) error {
	stored := storedResult{Outcome: r.Outcome, Open: r.Open}
	if r.Cause != nil {
		stored.Cause = r.Cause.Error()
	}
	data, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
}

// ReadResult reads what WriteResult stored.
func ReadResult(path string) (Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Result{}, err
	}
	var stored storedResult
	if err := json.Unmarshal(data, &stored); err != nil {
		return Result{}, fmt.Errorf("unreadable result: %w", err)
	}
	result := Result{Outcome: stored.Outcome, Open: stored.Open}
	switch stored.Outcome {
	case Clean, NeedsReview:
	case CannotRun:
		result.Cause = errors.New(stored.Cause)
	default:
		return Result{}, fmt.Errorf("unknown outcome %q", stored.Outcome)
	}
	return result, nil
}
