package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// LargeFilesKey is a reserved config key, not a check kind: the settings of the
// built-in size rule on the files a commit would hold.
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

func parseLargeFiles(raw json.RawMessage, w *warnings) (LargeFiles, error) {
	var v struct {
		MaxBytes *int64   `json:"max-bytes"`
		Allow    []string `json:"allow"`
	}
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("{")) || json.Unmarshal(raw, &v) != nil || slices.Contains(v.Allow, "") {
		return LargeFiles{}, errLargeFilesShape
	}
	w.unknown(LargeFilesKey+": ", raw, "max-bytes", "allow")
	l := LargeFiles{MaxBytes: defaultMaxFileBytes, Allow: v.Allow}
	if v.MaxBytes != nil {
		if *v.MaxBytes <= 0 {
			return LargeFiles{}, errLargeFilesShape
		}
		l.MaxBytes = *v.MaxBytes
	}
	return l, nil
}

// sizeSource is one place a commit could take a file's content from.
type sizeSource struct {
	files []string
	// size reports false for a path with no content to size: a submodule, or a
	// file that is gone.
	size   func(root, file string) (int64, bool, error)
	advice func(file string) string
}

// sizeSources lists what a commit would hold: always the staged blobs, plus the
// content of the files a changed or since run selected. They come in order of
// precedence for a file that is too large in more than one.
func sizeSources(root string, mode Mode, selected []string) ([]sizeSource, error) {
	staged, err := gitLines(root, "diff", "--cached", "--name-only", "-z", "--diff-filter=ACMR", "--ignore-submodules=all")
	if err != nil {
		return nil, err
	}
	sources := []sizeSource{{files: staged, size: stagedSize, advice: func(string) string { return "unstage the file" }}}
	switch mode {
	case ModeChanged:
		untracked, err := gitLines(root, "ls-files", "--others", "--exclude-standard", "-z")
		if err != nil {
			return nil, err
		}
		sources = append(sources, sizeSource{files: selected, size: worktreeSize, advice: func(f string) string {
			if slices.Contains(untracked, f) {
				return "delete it or add it to .gitignore"
			}
			return "shrink or revert the change"
		}})
	case ModeSince:
		sources = append(sources, sizeSource{files: selected, size: headSize, advice: func(string) string { return "remove it from the commits" }})
	}
	return sources, nil
}

func stagedSize(root, file string) (int64, bool, error) {
	out, err := gitLines(root, "cat-file", "-s", ":"+file)
	if err != nil {
		return 0, false, err
	}
	size, err := strconv.ParseInt(strings.TrimSpace(strings.Join(out, "")), 10, 64)
	if err != nil {
		return 0, false, fmt.Errorf("size of %s: %w", file, err)
	}
	return size, true, nil
}

// worktreeSize does not follow a symlink: git commits the link itself.
func worktreeSize(root, file string) (int64, bool, error) {
	info, err := os.Lstat(filepath.Join(root, file))
	if errors.Is(err, fs.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("size of %s: %w", file, err)
	}
	return info.Size(), !info.IsDir(), nil
}

func headSize(root, file string) (int64, bool, error) {
	out, err := gitLines(root, "ls-tree", "-z", "--format=%(objectsize)", "HEAD", "--", file)
	if err != nil {
		return 0, false, err
	}
	// git prints "-" for a submodule.
	size, err := strconv.ParseInt(strings.TrimSpace(strings.Join(out, "")), 10, 64)
	return size, err == nil, nil
}

// oversized describes, once each, the files over the limit that no glob allows.
func (l LargeFiles) oversized(root string, mode Mode, selected []string) ([]string, error) {
	sources, err := sizeSources(root, mode, selected)
	if err != nil {
		return nil, err
	}
	var found []string
	seen := map[string]bool{}
	for _, src := range sources {
		for _, f := range src.files {
			if seen[f] || slices.ContainsFunc(l.Allow, func(g string) bool { return MatchGlob(g, f) }) {
				continue
			}
			size, ok, err := src.size(root, f)
			if err != nil {
				return nil, err
			}
			if ok && size > l.MaxBytes {
				seen[f] = true
				found = append(found, fmt.Sprintf("%s is %d bytes, over the %d byte limit: %s", f, size, l.MaxBytes, src.advice(f)))
			}
		}
	}
	return found, nil
}

// checkFileSize returns the failing result of the size rule, or nil when every
// file passes: a pass adds no line, so it never turns a run that checked
// nothing into a pass.
func checkFileSize(root, runDir string, extra reserved, mode Mode, selected []string) (*KindResult, error) {
	found, err := extra.largeFiles.oversized(root, mode, selected)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	lines := append(found, fmt.Sprintf("to keep a large file, add a glob to %q.\"allow\" in %s", LargeFilesKey, extra.where))
	log := filepath.Join(runDir, kindFileSize+".log")
	if err := os.WriteFile(log, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		return nil, err
	}
	return &KindResult{Kind: kindFileSize, Status: StatusFail, Log: log, Tail: lines}, nil
}
