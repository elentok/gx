package check

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// goListPkg is the part of one `go list -json` package the affected walk reads.
type goListPkg struct {
	Dir, ImportPath                    string
	EmbedFiles                         []string
	Imports, TestImports, XTestImports []string
}

// goPackages runs one `go list` over every package of the module at root.
func goPackages(root string, env []string, tags []string) ([]goListPkg, error) {
	args := []string{"list", "-e", "-json=Dir,ImportPath,EmbedFiles,Imports,TestImports,XTestImports"}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	cmd := exec.Command("go", append(args, "./...")...)
	cmd.Dir, cmd.Env = root, env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %v: %s", err, strings.TrimSpace(stderr.String()))
	}
	var pkgs []goListPkg
	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); {
		var p goListPkg
		if err := dec.Decode(&p); err != nil {
			return nil, fmt.Errorf("go list: %v", err)
		}
		pkgs = append(pkgs, p)
	}
	return pkgs, nil
}

// affectedGoPackages lists the packages (as `./dir` arguments) a change to
// files can affect: the changed packages, their importers to a fixed point, and
// the packages whose tests import any of those (one hop). A package whose only
// changes are test files stands alone. binary is the config's list of tests that
// build the project's binary: `./pkg` or `./pkg:regexp`; they join on any Go
// file change.
func affectedGoPackages(root string, env, tags, files, binary []string) (pkgs []string, binaryRuns [][]string, err error) {
	list, err := goPackages(root, env, tags)
	if err != nil {
		return nil, nil, err
	}
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	rel := func(p goListPkg) string {
		dir := p.Dir
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		r, err := filepath.Rel(root, dir)
		if err != nil {
			return dir
		}
		return filepath.ToSlash(r)
	}
	byDir := map[string]*goListPkg{}
	byPath := map[string]*goListPkg{}
	for i := range list {
		byDir[rel(list[i])] = &list[i]
		byPath[list[i].ImportPath] = &list[i]
	}
	embedded := map[string]*goListPkg{}
	for i := range list {
		p := &list[i]
		for _, f := range p.EmbedFiles {
			embedded[path.Join(rel(*p), f)] = p
		}
	}
	nearest := func(f string) *goListPkg {
		for d := path.Dir(filepath.ToSlash(f)); ; d = path.Dir(d) {
			if p := byDir[d]; p != nil {
				return p
			}
			if d == "." || d == "/" {
				return nil
			}
		}
	}

	set := map[string]bool{}
	var testOnly []*goListPkg
	anyGo := false
	for _, f := range files {
		switch {
		case strings.HasSuffix(f, "_test.go"):
			anyGo = true
			if p := nearest(f); p != nil {
				testOnly = append(testOnly, p)
			}
		case strings.HasSuffix(f, ".go"):
			anyGo = true
			if p := nearest(f); p != nil {
				set[p.ImportPath] = true
			}
		default:
			if p := embedded[filepath.ToSlash(f)]; p != nil {
				set[p.ImportPath] = true
			}
		}
	}
	// Reverse import edges to a fixed point.
	for grew := true; grew; {
		grew = false
		for _, p := range list {
			if !set[p.ImportPath] && slices.ContainsFunc(p.Imports, func(i string) bool { return set[i] }) {
				set[p.ImportPath], grew = true, true
			}
		}
	}
	picked := map[string]bool{}
	for _, p := range list {
		if set[p.ImportPath] ||
			slices.ContainsFunc(p.TestImports, func(i string) bool { return set[i] }) ||
			slices.ContainsFunc(p.XTestImports, func(i string) bool { return set[i] }) {
			picked[rel(p)] = true
		}
	}
	for _, p := range testOnly {
		picked[rel(*p)] = true
	}

	// A binary test of a package already picked adds nothing.
	byPkg := map[string][]string{}
	if anyGo {
		for _, entry := range binary {
			dir, run, _ := strings.Cut(entry, ":")
			dir = strings.TrimPrefix(path.Clean(dir), "./")
			if picked[dir] {
				continue
			}
			byPkg[dir] = append(byPkg[dir], run)
		}
	}
	for _, dir := range slices.Sorted(maps.Keys(byPkg)) {
		runs := byPkg[dir]
		argv := []string{}
		if !slices.Contains(runs, "") {
			argv = append(argv, "-run", strings.Join(runs, "|"))
		}
		binaryRuns = append(binaryRuns, append(argv, goArg(dir)))
	}
	for _, dir := range slices.Sorted(maps.Keys(picked)) {
		pkgs = append(pkgs, goArg(dir))
	}
	return pkgs, binaryRuns, nil
}

func goArg(dir string) string {
	if dir == "." {
		return "."
	}
	return "./" + dir
}
