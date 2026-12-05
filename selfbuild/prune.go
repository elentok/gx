package selfbuild

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"syscall"
	"time"

	"github.com/elentok/gx/fsutil"
)

// Every worktree gets its own entry dir (see checkoutBinary) and nothing tells
// gx when a worktree goes away, so a build removes the entries nobody used for
// a while. An entry dir's mtime is its last use: `go build` may leave an
// up-to-date binary untouched. A gx building or running an entry holds a shared
// flock on its dir, which the kernel drops however that gx ends.

// unusedEntryAge is how long an entry stays after its last use.
const unusedEntryAge = 6 * time.Hour

// entryName matches the dirs checkoutBinary makes; prune removes nothing else.
var entryName = regexp.MustCompile(`^[0-9a-f]{16}$`)

// holdEntry makes the entry dir, stamps it as used now and keeps prune off it
// until release.
func holdEntry(dir string) (release func(), err error) {
	for {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
		f, err := os.Open(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		// Without the lock the fresh stamp still protects the entry.
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_SH)
		// A prune holding the lock may have removed the dir meanwhile.
		if !fsutil.StillAt(f, dir) {
			f.Close()
			continue
		}
		now := time.Now()
		_ = os.Chtimes(dir, now, now)
		return func() { f.Close() }, nil
	}
}

// RemoveIdle removes every checkout build of stateDir that no gx holds, however
// recently it was used. It is for freeing disk space: the next call rebuilds.
func RemoveIdle(stateDir, executable string) {
	prune(filepath.Join(stateDir, "checkout-bin"), executable, 0)
}

// prune removes the entries of binDir unused for minIdle, except the one holding
// executable. It is best effort: what it cannot remove stays.
func prune(binDir, executable string, minIdle time.Duration) {
	entries, err := os.ReadDir(binDir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-minIdle)
	for _, e := range entries {
		dir := filepath.Join(binDir, e.Name())
		if e.IsDir() && entryName.MatchString(e.Name()) && !sameBinary(executable, filepath.Join(dir, "gx")) {
			removeUnused(dir, cutoff)
		}
	}
}

func removeUnused(dir string, cutoff time.Time) {
	f, err := os.Open(dir)
	if err != nil {
		return
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return
	}
	// Read the stamp under the lock: a gx may have just used the entry.
	if info, err := f.Stat(); err != nil || info.ModTime().After(cutoff) {
		return
	}
	_ = os.RemoveAll(dir)
}
