package codex

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"github.com/elentok/gx/codexsession"
)

var rolloutDateRE = regexp.MustCompile(`^rollout-(\d{4})-(\d{2})-(\d{2})`)

// runUnarchive is `codex unarchive <id>`: it moves the rollout of id from the
// archive folder to its dated folder under sessions.
func runUnarchive(id string) error {
	home, err := codexHome()
	if err != nil {
		return err
	}
	told, err := os.ReadFile(CodexUnarchiveErrorPath(home))
	if err == nil {
		return errors.New(string(told))
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	path, archived, ok, err := codexsession.RolloutByID(home, id)
	if err != nil {
		return err
	}
	if !ok || !archived {
		return fmt.Errorf("fakecodex: no archived session %q", id)
	}
	date := rolloutDateRE.FindStringSubmatch(filepath.Base(path))
	if date == nil {
		return fmt.Errorf("fakecodex: no date in rollout name %q", path)
	}
	dir := filepath.Join(home, "sessions", date[1], date[2], date[3])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	return os.Rename(path, filepath.Join(dir, filepath.Base(path)))
}
