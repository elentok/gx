package presentations

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets"
)

// Entry is one presentation of a list.
type Entry struct {
	Project, Name, Title string
	// Unreadable marks a presentation that cannot be shown at all; it has no Title.
	Unreadable bool
}

// Address is the "project:name" of the presentation.
func (e Entry) Address() string { return e.Project + ":" + e.Name }

// List returns the presentations of every live project, sorted by address.
func List(storePath, dataDir string) ([]Entry, error) {
	projects, err := tickets.ProjectDirs(storePath)
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, dir := range projects {
		folder, project := filepath.Base(dir), tickets.ProjectName(dir)
		names, err := os.ReadDir(projectDocs(dataDir, folder))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			return nil, err
		}
		for _, d := range names {
			if !d.IsDir() || CheckName(d.Name()) != nil {
				continue
			}
			data, err := os.ReadFile(File(dataDir, folder, d.Name()))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			e := Entry{Project: project, Name: d.Name()}
			title, ok := shownTitle(data)
			e.Title, e.Unreadable = title, err != nil || !ok
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b Entry) int { return strings.Compare(a.Address(), b.Address()) })
	return out, nil
}

// shownTitle reads the title of a file that can be shown. It is looser than
// Parse, so a hand edit that breaks only one part does not hide the whole
// presentation.
func shownTitle(data []byte) (title string, ok bool) {
	var p struct {
		Version int
		Title   string
		Slides  []struct {
			Layout, Title string
			Columns       []json.RawMessage
		}
	}
	if json.Unmarshal(data, &p) != nil || p.Version != 1 || len(p.Slides) == 0 {
		return "", false
	}
	for _, s := range p.Slides {
		content := s.Layout == "content" && len(s.Columns) >= 1 && len(s.Columns) <= 2
		if strings.TrimSpace(s.Title) == "" || (s.Layout != "opening" && !content) {
			return "", false
		}
	}
	return p.Title, true
}
