package projects

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/server/files"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// maxFolderEntries caps one completion answer.
const maxFolderEntries = 100

// These are functions, not Registry methods, to stay under the method limit.
func folders(p *Registry, w http.ResponseWriter, r *http.Request) {
	home, _ := p.EnvHome()
	wire.WriteJSON(w, completeFolder(home, denyChecker(p.cfg()), r.URL.Query().Get("path")))
}

// completeFolder lists the folders under the typed path that start with its
// last segment. Anything it may not list answers an empty list, never an error.
// It reads no file contents and starts no git process.
func completeFolder(home string, deny *files.Checker, typed string) ops.FolderCompletion {
	res := ops.FolderCompletion{Entries: []ops.FolderEntry{}}
	res.Home = home
	if home == "" {
		return res
	}
	if typed == "~" {
		typed = "~/"
	}
	// Split before expanding: ExpandHome cleans, which would eat the prefix.
	i := strings.LastIndex(typed, "/")
	dir, prefix := ExpandHome(typed[:i+1], home), typed[i+1:]
	if !filepath.IsAbs(dir) {
		return res
	}
	dir = filepath.Clean(dir)

	rawHome := filepath.Clean(home)
	realHome := files.Resolve(home)
	inHome := func(path string) bool {
		return insideAny(path, []string{rawHome, realHome}) && insideAny(files.Resolve(path), []string{realHome})
	}
	if !inHome(dir) || deny.DeniedDir(dir) {
		return res
	}
	list, err := os.ReadDir(dir)
	if err != nil {
		return res
	}
	listable := func(e os.DirEntry) bool {
		name := e.Name()
		if !strings.HasPrefix(name, prefix) || (strings.HasPrefix(name, ".") && !strings.HasPrefix(prefix, ".")) {
			return false
		}
		full := filepath.Join(dir, name)
		if e.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(full); err != nil || !info.IsDir() || !inHome(full) {
				return false
			}
		} else if !e.IsDir() {
			return false
		}
		return !deny.DeniedDir(full)
	}
	for _, e := range list {
		if !listable(e) {
			continue
		}
		name := e.Name()
		res.Entries = append(res.Entries, ops.FolderEntry{Name: name, Path: filepath.Join(dir, name)})
		if len(res.Entries) == maxFolderEntries {
			break
		}
	}
	return res
}

func denyChecker(c Env) *files.Checker {
	return files.NewDenyChecker(files.NewGxDirs(
		c.Env, c.StateDir, c.SessionsDir, c.ConversationsDir, c.ConfigPath, c.TicketStore))
}

func insideAny(path string, roots []string) bool {
	for _, r := range roots {
		if path == r || strings.HasPrefix(path, r+string(filepath.Separator)) {
			return true
		}
	}
	return false
}
