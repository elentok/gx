package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// LargeFilesKey is a reserved config key, not a check kind: the settings of the
// built-in size rule on staged files.
const LargeFilesKey = "large-files"

// kindFileSize is the result line of the built-in size rule. It has no config
// command, so it is not one of Kinds and appears only when it fails.
const kindFileSize = "filesize"

const defaultMaxFileBytes = 1_000_000

// LargeFiles configures the size rule. Allow holds globs on repo-relative paths.
type LargeFiles struct {
	MaxBytes int64
	Allow    []string
}

var errLargeFilesShape = errors.New(LargeFilesKey + `: want {"max-bytes": positive number, "allow": [globs]}; ` + RebuildHint)

func parseLargeFiles(raw json.RawMessage) (LargeFiles, error) {
	var v struct {
		MaxBytes *int64   `json:"max-bytes"`
		Allow    []string `json:"allow"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) || dec.Decode(&v) != nil || slices.Contains(v.Allow, "") {
		return LargeFiles{}, errLargeFilesShape
	}
	l := LargeFiles{MaxBytes: defaultMaxFileBytes, Allow: v.Allow}
	if v.MaxBytes != nil {
		if *v.MaxBytes <= 0 {
			return LargeFiles{}, errLargeFilesShape
		}
		l.MaxBytes = *v.MaxBytes
	}
	return l, nil
}

// oversized describes each staged file over the limit that no glob allows. It
// sizes the staged blob, which is what a commit would hold.
func (l LargeFiles) oversized(root string) ([]string, error) {
	// A submodule has no blob to size.
	staged, err := gitLines(root, "diff", "--cached", "--name-only", "-z", "--diff-filter=ACMR", "--ignore-submodules=all")
	if err != nil {
		return nil, err
	}
	var found []string
	for _, f := range staged {
		if slices.ContainsFunc(l.Allow, func(g string) bool { return matchGlob(g, f) }) {
			continue
		}
		out, err := gitLines(root, "cat-file", "-s", ":"+f)
		if err != nil {
			return nil, err
		}
		size, err := strconv.ParseInt(strings.TrimSpace(strings.Join(out, "")), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("size of %s: %w", f, err)
		}
		if size > l.MaxBytes {
			found = append(found, fmt.Sprintf("%s is %d bytes, over the %d byte limit", f, size, l.MaxBytes))
		}
	}
	return found, nil
}

// checkFileSize returns the failing result of the size rule, or nil when every
// staged file passes: a pass adds no line, so it never turns a run that
// checked nothing into a pass.
func checkFileSize(root, runDir string, l LargeFiles) (*KindResult, error) {
	found, err := l.oversized(root)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	lines := append(found, fmt.Sprintf("unstage the file, or add a glob to %q.\"allow\" in %s", LargeFilesKey, RepoConfigPath))
	log := filepath.Join(runDir, kindFileSize+".log")
	if err := os.WriteFile(log, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return nil, err
	}
	return &KindResult{Kind: kindFileSize, Status: StatusFail, Log: log, Tail: lines}, nil
}
