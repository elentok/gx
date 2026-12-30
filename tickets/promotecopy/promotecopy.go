// Package promotecopy keeps the saved copy of an unfinished promote. A promote
// deletes a Design before it creates the Initiative, so until it finishes the
// copy is the only holder of the inputs, and it holds the Initiative's names.
//
// A copy is the folder <projectDir>/.promotes/<name>: copy.json, images/ and
// .attached-files/<id>/<name>, which the store's .gitignore keeps out of git.
// It is renamed into place whole and renamed away before it is deleted, and
// every dot-prefixed or file-less folder is ignored.
package promotecopy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/tickets/epicwrite"
)

const (
	rootName  = ".promotes"
	fileName  = "copy.json"
	imagesDir = "images"
	// designSuffix is the second name a copy holds: the Initiative needs both
	// free, so an epic made under it would make the retry fail for good.
	designSuffix = "-design"
)

// Copy holds the inputs of the Initiative a promote has not created yet. It
// holds no built Initiative, so a finish after a gx upgrade writes the current
// format.
type Copy struct {
	Name     string `json:"name"`
	Body     string `json:"body"`
	Findings string `json:"findings"`
	// Images are file names in the stored copy; Read returns the paths of the
	// copy's own files. Save ignores it.
	Images []string `json:"images"`
	// Files are the attached files. Save copies each Src into the copy, and Read
	// returns the copy's own paths.
	Files      []epicwrite.AttachedFile `json:"files,omitempty"`
	Workspace  string                   `json:"workspace"`
	Unfinished bool                     `json:"unfinished"`
}

// Dir is the folder of the project's copy name.
func Dir(projectDir, name string) string {
	return filepath.Join(projectDir, rootName, name)
}

func validName(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && filepath.Base(name) == name
}

// Save stores c and its own copies of the images imageSrcs and of c.Files. It
// refuses a name that already has a copy. The caller runs
// epicwrite.IgnoreAttachedFiles first.
func Save(projectDir string, c Copy, imageSrcs []string) error {
	if !validName(c.Name) {
		return fmt.Errorf("%q is not a promote name", c.Name)
	}
	exists, err := Exists(projectDir, c.Name)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("a copy of %q already exists at %s", c.Name, Dir(projectDir, c.Name))
	}
	root := filepath.Join(projectDir, rootName)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(root, ".tmp-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp) // nothing is left there once renamed

	if err := os.Chmod(tmp, 0o755); err != nil {
		return err
	}
	if err := fsutil.CopyFiles(imageSrcs, filepath.Join(tmp, imagesDir)); err != nil {
		return err
	}
	c.Images = nil
	for _, src := range imageSrcs {
		c.Images = append(c.Images, filepath.Base(src))
	}
	if err := epicwrite.CopyAttachedFiles(c.Files, tmp); err != nil {
		return err
	}
	// The stored copy moves, so it keeps names only.
	stored := make([]epicwrite.AttachedFile, len(c.Files))
	for i, f := range c.Files {
		stored[i] = epicwrite.AttachedFile{ID: f.ID, Src: filepath.Base(f.Src)}
	}
	c.Files = stored
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, fileName), raw, 0o644); err != nil {
		return err
	}
	// A folder without a copy file is a leftover that would block the rename.
	if err := os.RemoveAll(Dir(projectDir, c.Name)); err != nil {
		return err
	}
	return os.Rename(tmp, Dir(projectDir, c.Name))
}

// Writable says why a copy could not be saved, without saving one.
func Writable(projectDir string) error {
	root := filepath.Join(projectDir, rootName)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	probe, err := os.MkdirTemp(root, ".probe-")
	if err != nil {
		return err
	}
	return os.Remove(probe)
}

// Read returns the copy name.
func Read(projectDir, name string) (Copy, error) {
	var c Copy
	if !validName(name) {
		return c, fmt.Errorf("%q is not a promote name: %w", name, fs.ErrNotExist)
	}
	dir := Dir(projectDir, name)
	raw, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("%s: %w", filepath.Join(dir, fileName), err)
	}
	for i, image := range c.Images {
		c.Images[i] = filepath.Join(dir, imagesDir, image)
	}
	for i, f := range c.Files {
		c.Files[i].Src = epicwrite.AttachedPath(dir, f)
	}
	return c, nil
}

// List returns the names of the project's copies, sorted. It reads none of them,
// and lists one it cannot look into, so that the caller's Read reports it
// without hiding the others.
func List(projectDir string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(projectDir, rootName))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		exists, err := Exists(projectDir, e.Name())
		// ENOTDIR is a stray file, not a copy.
		if errors.Is(err, syscall.ENOTDIR) || (err == nil && !exists) {
			continue
		}
		names = append(names, e.Name())
	}
	return names, nil
}

// Exists reports whether the project has a copy of exactly this name.
func Exists(projectDir, name string) (bool, error) {
	if !validName(name) {
		return false, nil
	}
	_, err := os.Stat(filepath.Join(Dir(projectDir, name), fileName))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// Remove deletes the copy name. A missing copy is not an error.
func Remove(projectDir, name string) error {
	exists, err := Exists(projectDir, name)
	if err != nil || !exists {
		return err
	}
	trash, err := os.MkdirTemp(filepath.Join(projectDir, rootName), ".removed-")
	if err != nil {
		return err
	}
	if err := os.Rename(Dir(projectDir, name), filepath.Join(trash, name)); err != nil {
		return err
	}
	return os.RemoveAll(trash)
}

// Held says why name is held by an unfinished promote, or "". A copy holds its
// own name and that name plus "-design". The copy named except is left out, so
// that a promote can check its own names.
func Held(projectDir, name, except string) (string, error) {
	candidates := []string{name}
	if base, ok := strings.CutSuffix(name, designSuffix); ok {
		candidates = append(candidates, base)
	}
	for _, copyName := range candidates {
		if copyName == except {
			continue
		}
		exists, err := Exists(projectDir, copyName)
		if err != nil {
			return "", err
		}
		if exists {
			return fmt.Sprintf("epic name %q is held: a promote of %q is unfinished, and its saved copy is at %s",
				name, copyName, Dir(projectDir, copyName)), nil
		}
	}
	return "", nil
}
