package presentationlist

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/presentations"
	wirelist "github.com/elentok/gx/server/wire/presentationlist"
	"github.com/elentok/gx/tickets"
)

// Docs returns the ticket store and the environment that locates the docs folder.
type Docs func() (storePath string, env []string)

// dirs returns the ticket store and the data folder.
func (d Docs) dirs() (storePath, dataDir string, err error) {
	storePath, env := d()
	dataDir, err = config.DirsFrom(env).DataDir()
	return storePath, dataDir, err
}

// locate returns the project, name and slides.json of the presentation at
// address, or presentations.ErrNoPresentation. The project is only compared
// with the registered ones: its folder, not the request, becomes the path.
func locate(storePath, dataDir, address string) (project, name, path string, err error) {
	project, name, _ = strings.Cut(address, ":")
	if presentations.CheckName(name) != nil {
		return "", "", "", presentations.ErrNoPresentation
	}
	dir, err := tickets.ProjectDirByName(storePath, project)
	var unknown *tickets.AddressError
	if errors.As(err, &unknown) {
		return "", "", "", presentations.ErrNoPresentation
	} else if err != nil {
		return "", "", "", err
	}
	path = presentations.File(dataDir, filepath.Base(dir), name)
	// The list skips a linked folder, so it has no address here either.
	if info, err := os.Lstat(filepath.Dir(path)); err != nil || !info.IsDir() {
		return "", "", "", presentations.ErrNoPresentation
	}
	return project, name, path, nil
}

// Show reads the presentation at address. It returns
// presentations.ErrNoPresentation for any address that has none.
func Show(storePath, dataDir, address string) (wirelist.Presentation, error) {
	var out wirelist.Presentation
	project, name, path, err := locate(storePath, dataDir, address)
	if err != nil {
		return out, err
	}
	shown, err := presentations.ReadShown(path, name)
	if err != nil {
		return out, err
	}
	return wirelist.Presentation{
		Address: address, Project: project, UpdatedAt: shown.UpdatedAt,
		Title: shown.Title, Slides: shown.Slides, Reason: shown.Reason,
	}, nil
}
