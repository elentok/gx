package mockresults

import (
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// pictureDir holds the pictures inside the epic folder, so that they move with
// the epic when it is archived.
const pictureDir = "mock-pictures"

// Pictures is the mock and the build shot of a state that has a difference.
type Pictures struct{ Mock, Build []byte }

// PictureUnit names the state a pair of pictures belongs to.
type PictureUnit struct {
	TicketPath         string
	File, State, Width string // File is the resolved mock path
}

// paths are the files of the pair. The mock is named relative to the epic folder,
// so a mock inside it keeps its name when the folder moves.
func (u PictureUnit) paths() (mock, build string) {
	epic := filepath.Dir(filepath.Dir(u.TicketPath))
	base := filepath.Join(epic, pictureDir, baseName(epic, u.File, u.State, u.Width))
	return base + mockSuffix, base + ",build.png"
}

const mockSuffix = ",mock.png"

func baseName(epicDir, file, state, width string) string {
	if rel, err := filepath.Rel(epicDir, file); err == nil && !strings.HasPrefix(rel, "..") {
		file = rel
	}
	return url.PathEscape(file) + "," + url.PathEscape(state) + "," + url.PathEscape(width)
}

// MockPictureName is the mock picture's file name in the epic's picture folder,
// for a reader that has no ticket.
func MockPictureName(epicDir, file, state, width string) string {
	return baseName(epicDir, file, state, width) + mockSuffix
}

// Names are the file names of the pair inside the epic's picture folder.
func (u PictureUnit) Names() (mock, build string) {
	mock, build = u.paths()
	return filepath.Base(mock), filepath.Base(build)
}

// SavePictures stores the pair of u, in place of an earlier one.
func SavePictures(u PictureUnit, p Pictures) error {
	mock, build := u.paths()
	if err := os.MkdirAll(filepath.Dir(mock), 0o755); err != nil {
		return err
	}
	return errors.Join(os.WriteFile(mock, p.Mock, 0o644), os.WriteFile(build, p.Build, 0o644))
}

// SaveMockPicture stores only the mock shot of u, whose build could not be shot.
func SaveMockPicture(u PictureUnit, data []byte) error {
	if err := RemovePictures(u); err != nil {
		return err
	}
	mock, _ := u.paths()
	if err := os.MkdirAll(filepath.Dir(mock), 0o755); err != nil {
		return err
	}
	return os.WriteFile(mock, data, 0o644)
}

// ReadPictures reads the pair of u. The error is fs.ErrNotExist when there is none.
func ReadPictures(u PictureUnit) (Pictures, error) {
	mock, build := u.paths()
	m, err := os.ReadFile(mock)
	if err != nil {
		return Pictures{}, err
	}
	b, err := os.ReadFile(build)
	if err != nil {
		return Pictures{}, err
	}
	return Pictures{m, b}, nil
}

// RemovePictures deletes the pair of u; it is no error when there is none.
func RemovePictures(u PictureUnit) error {
	var errs []error
	mock, build := u.paths()
	for _, path := range []string{mock, build} {
		if err := os.Remove(path); !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
