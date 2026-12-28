package presentations

import (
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

// Folder is a folder that can hold a presentation. It is one only if the file at
// Path exists.
type Folder struct{ Project, Name, Path string }

// Folders returns the presentation folders of every live project. A project
// whose folder cannot be read goes to bad; an error from bad ends the walk.
func Folders(storePath, dataDir string, bad func(project string, err error) error) ([]Folder, error) {
	projects, err := tickets.ProjectDirs(storePath)
	if err != nil {
		return nil, err
	}
	var out []Folder
	for _, dir := range projects {
		folder, project := filepath.Base(dir), tickets.ProjectName(dir)
		names, err := os.ReadDir(projectDocs(dataDir, folder))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		} else if err != nil {
			if err := bad(project, err); err != nil {
				return nil, err
			}
			continue
		}
		for _, d := range names {
			if d.IsDir() && CheckName(d.Name()) == nil {
				out = append(out, Folder{project, d.Name(), File(dataDir, folder, d.Name())})
			}
		}
	}
	return out, nil
}

// List returns the presentations of every live project, sorted by address.
func List(storePath, dataDir string) ([]Entry, error) {
	folders, err := Folders(storePath, dataDir, func(_ string, err error) error { return err })
	if err != nil {
		return nil, err
	}
	var out []Entry
	for _, f := range folders {
		shown, err := ReadShown(f.Path, f.Name)
		if errors.Is(err, ErrNoPresentation) {
			continue
		}
		e := Entry{Project: f.Project, Name: f.Name, Unreadable: err != nil || shown.Reason != ""}
		if !e.Unreadable {
			e.Title = shown.Title
		}
		out = append(out, e)
	}
	slices.SortFunc(out, func(a, b Entry) int { return strings.Compare(a.Address(), b.Address()) })
	return out, nil
}
