// Package importguard keeps the CLI commands free of the server. A command that
// imports the root server package drags in the whole server tree, so every
// `gx tickets` call would link, and a later binary split would be impossible.
package importguard

import (
	"go/build"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	modulePath = "github.com/elentok/gx"
	serverRoot = "github.com/elentok/gx/server"
)

// mayReachServer are the packages allowed to depend on the root server
// package. cmd registers serverctl; serverctl runs the server; tui starts one
// through serverctl; cmdtest is the test harness. Shrink this list, never
// grow it. Talk to the server through apiclient, and name its socket with
// server/socketpath.
var mayReachServer = []string{
	"github.com/elentok/gx/cmd",
	"github.com/elentok/gx/cmd/cmdtest",
	"github.com/elentok/gx/cmd/serverctl",
	"github.com/elentok/gx/cmd/tui",
}

// moduleRoot finds the directory holding go.mod, starting at the test's cwd.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

// importGraph reads package imports straight from the source files, in
// process, so the test spawns nothing. Like `go list .Deps` it ignores test
// files and honours build constraints.
type importGraph struct {
	root  string
	cache map[string][]string // import path -> in-module imports
}

func (g *importGraph) imports(t *testing.T, path string) []string {
	if imps, ok := g.cache[path]; ok {
		return imps
	}
	g.cache[path] = nil // guards against import cycles
	dir := filepath.Join(g.root, filepath.FromSlash(strings.TrimPrefix(path, modulePath)))
	pkg, err := build.ImportDir(dir, 0)
	if err != nil {
		if _, ok := err.(*build.NoGoError); ok {
			return nil
		}
		t.Fatalf("read %s: %v", path, err)
	}
	var imps []string
	for _, imp := range pkg.Imports {
		if imp == modulePath || strings.HasPrefix(imp, modulePath+"/") {
			imps = append(imps, imp)
		}
	}
	g.cache[path] = imps
	return imps
}

// deps returns every in-module package path reaches, transitively.
func (g *importGraph) deps(t *testing.T, path string) map[string]bool {
	seen := map[string]bool{}
	var walk func(string)
	walk = func(p string) {
		for _, imp := range g.imports(t, p) {
			if !seen[imp] {
				seen[imp] = true
				walk(imp)
			}
		}
	}
	walk(path)
	return seen
}

func TestCommandsDoNotDependOnServer(t *testing.T) {
	root := moduleRoot(t)
	g := &importGraph{root: root, cache: map[string][]string{}}

	var pkgs []string
	cmdDir := filepath.Join(root, "cmd")
	err := filepath.WalkDir(cmdDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if p != cmdDir && (strings.HasPrefix(d.Name(), ".") || strings.HasPrefix(d.Name(), "_") || d.Name() == "testdata") {
			return filepath.SkipDir
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		path := modulePath + "/" + filepath.ToSlash(rel)
		if _, err := build.ImportDir(p, 0); err == nil {
			pkgs = append(pkgs, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk cmd: %v", err)
	}
	if len(pkgs) == 0 {
		t.Fatal("found no packages under cmd")
	}

	for _, pkg := range pkgs {
		if slices.Contains(mayReachServer, pkg) {
			continue
		}
		if g.deps(t, pkg)[serverRoot] {
			t.Errorf("%s depends on the root server package; use server/socketpath or apiclient instead of importing server", pkg)
		}
	}
}
