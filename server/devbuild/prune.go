package devbuild

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// LogDir is where the build logs of the server using stateDir live.
func LogDir(stateDir string) string { return filepath.Join(stateDir, "logs", "build") }

// Prune removes the build logs in dir that were last written more than maxAge
// before now. The latest one always stays. It returns the removed files' names.
func Prune(dir string, maxAge time.Duration, now time.Time) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var logs []fs.FileInfo
	latest := -1
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), logPrefix) || !strings.HasSuffix(e.Name(), logSuffix) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue // removed since the listing
		}
		logs = append(logs, info)
		if latest < 0 || info.ModTime().After(logs[latest].ModTime()) {
			latest = len(logs) - 1
		}
	}
	var pruned []string
	var errs []error
	for i, info := range logs {
		if i == latest || now.Sub(info.ModTime()) <= maxAge {
			continue
		}
		if err := os.Remove(filepath.Join(dir, info.Name())); err != nil {
			errs = append(errs, err)
			continue
		}
		pruned = append(pruned, info.Name())
	}
	return pruned, errors.Join(errs...)
}
