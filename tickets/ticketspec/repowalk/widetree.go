package repowalk

import (
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// MaxTestDirs is the most test packages a `/...` argument of a quoted Go test
// command may cover.
const MaxTestDirs = 20

// wideTreeSections are where a command is one to run. What to build may quote a
// slow one as evidence.
var wideTreeSections = []string{"Test seams", "Where to look", "Acceptance criteria"}

// TreeArgs returns the folder of every `/...` package argument in args, as run
// from dir. An argument with a placeholder or variable names no folder.
func TreeArgs(dir string, args []string) []string {
	var trees []string
	for _, a := range args {
		if strings.HasPrefix(a, "./") && strings.HasSuffix(a, "/...") && !strings.ContainsAny(a, "<>*$~{}") {
			trees = append(trees, path.Join(dir, strings.TrimSuffix(a, "...")))
		}
	}
	return trees
}

// WideTreeProblem says why a command in section may not name the tree at root,
// or "". A -run pattern does not excuse a wide one: go test still builds and
// starts every package.
func WideTreeProblem(section, root string, skipDirs map[string]bool) string {
	if !slices.Contains(wideTreeSections, section) {
		return ""
	}
	// go's own `/...` leaves testdata out.
	skip := maps.Clone(skipDirs)
	skip["testdata"] = true
	dirs := map[string]bool{}
	Files(root, skip, func(p string, _ fs.DirEntry) {
		if strings.HasSuffix(p, "_test.go") {
			dirs[filepath.Dir(p)] = true
		}
	})
	if len(dirs) <= MaxTestDirs {
		return ""
	}
	return fmt.Sprintf("covers %d test packages: name the packages that hold the tests, such as `./<dir>/<pkg>`", len(dirs))
}
