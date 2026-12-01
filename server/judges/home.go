package judges

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"

	"github.com/elentok/gx/tickets"
)

// CodexHome is the judge's own Codex home, the same on every launch.
func (j *Judges) CodexHome(judge tickets.Address) string {
	return filepath.Join(j.d.StateDir, "judges", url.QueryEscape(judge.String())+".codex")
}

// PrepareCodexHome makes the judge's Codex home with the login of the person's
// Codex home, and saves it on the judge's record. The login files are symlinks:
// a token refresh through a copy logs the person out.
func (j *Judges) PrepareCodexHome(judge tickets.Address, personHome string) (string, error) {
	login := filepath.Join(personHome, "auth.json")
	if _, err := os.Stat(login); errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("a Codex judge needs the login file %s: a keyring login is not visible in a judge's home", login)
	} else if err != nil {
		return "", err
	}
	home := j.CodexHome(judge)
	if err := os.MkdirAll(home, 0o700); err != nil {
		return "", err
	}
	// auth.lock may not exist yet; Codex then creates it through the link.
	for _, name := range []string{"auth.json", "auth.lock"} {
		link := filepath.Join(home, name)
		if err := os.Remove(link); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if err := os.Symlink(filepath.Join(personHome, name), link); err != nil {
			return "", err
		}
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	rec, ok, err := j.load(judge.String())
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New(unknownJudge(judge.String()))
	}
	rec.CodexHome = home
	return home, j.save(rec)
}
