package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const readTheCode = " Read the code instead."

// usesReactRouter reports whether dir's package.json depends on react-router.
func usesReactRouter(dir string) (bool, error) {
	path := filepath.Join(dir, "package.json")
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("cannot read %s: %w.%s", path, err, readTheCode)
	}
	var pkg struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return false, fmt.Errorf("cannot read %s: %w.%s", path, err, readTheCode)
	}
	_, dep := pkg.Dependencies["react-router"]
	_, dev := pkg.DevDependencies["react-router"]
	return dep || dev, nil
}

// findProject is the nearest React Router project at or above cwd, else the
// only one directly under the repo root.
func findProject(cwd string) (string, error) {
	root := ""
	for dir := cwd; ; dir = filepath.Dir(dir) {
		ok, err := usesReactRouter(dir)
		if ok || err != nil {
			return dir, err
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			root = dir
			break
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	var found []string
	if root != "" {
		entries, err := os.ReadDir(root)
		if err != nil {
			return "", fmt.Errorf("cannot read %s: %w.%s", root, err, readTheCode)
		}
		for _, e := range entries {
			if !e.IsDir() || e.Name() == "node_modules" {
				continue
			}
			dir := filepath.Join(root, e.Name())
			ok, err := usesReactRouter(dir)
			if err != nil {
				return "", err
			}
			if ok {
				found = append(found, dir)
			}
		}
	}
	switch len(found) {
	case 1:
		return found[0], nil
	case 0:
		return "", errors.New("no project that depends on react-router here: name it with --dir." + readTheCode)
	}
	return "", fmt.Errorf("several projects depend on react-router (%s): pick one with --dir", strings.Join(found, ", "))
}
