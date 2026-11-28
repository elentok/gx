package codexsession

import (
	"bufio"
	"encoding/json"
	"os"
)

// maxLineBytes bounds one rollout line; a tool output can make a very long one.
const maxLineBytes = 10 * 1024 * 1024

// scanLinesUntil decodes each line of the rollout at path into a T and calls fn
// with it until fn returns false. A torn or malformed line is skipped.
func scanLinesUntil[T any](path string, fn func(line T) bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
	for scanner.Scan() {
		var line T
		if json.Unmarshal(scanner.Bytes(), &line) != nil {
			continue
		}
		if !fn(line) {
			return nil
		}
	}
	return scanner.Err()
}

// scanLines is scanLinesUntil over the whole file.
func scanLines[T any](path string, fn func(line T)) error {
	return scanLinesUntil(path, func(line T) bool {
		fn(line)
		return true
	})
}

// scanRollout calls fn with each matching session_meta line of the rollout at
// path and the lines that follow it, up to a session_meta of another session or
// cwd. This keeps a same-named rollout of another worktree out.
func scanRollout(path, cwd, sessionID string, fn func(line sessionLine)) error {
	matching := false
	return scanLines(path, func(line sessionLine) {
		if line.Type == "session_meta" {
			matching = line.isMetaOf(cwd, sessionID)
		}
		if matching {
			fn(line)
		}
	})
}

// scanSession runs read on every rollout file of sessionID under home and folds
// the values it finds with merge. ok is false when no file has one, or when cwd
// or sessionID is empty.
func scanSession[T any](
	home, cwd, sessionID string,
	read func(path, cwd, sessionID string) (T, bool, error),
	merge func(prev, next T) T,
) (value T, ok bool, err error) {
	var zero T
	if cwd == "" || sessionID == "" {
		return zero, false, nil
	}
	err = walkSessionFiles(home, sessionID, func(path string) error {
		next, valid, readErr := read(path, cwd, sessionID)
		if readErr != nil || !valid {
			return readErr
		}
		if ok {
			next = merge(value, next)
		}
		value, ok = next, true
		return nil
	})
	if err != nil {
		return zero, false, err
	}
	return value, ok, nil
}

// lastFile is the scanSession merge where the file walked last wins.
func lastFile[T any](_, next T) T { return next }
