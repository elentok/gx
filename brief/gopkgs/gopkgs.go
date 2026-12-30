// Package gopkgs reads the package arguments of a go test command line.
package gopkgs

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ValueFlags take their value as the next argument when written without "=".
var ValueFlags = []string{
	"run", "skip", "count", "timeout", "parallel", "p", "cpu", "tags", "exec",
	"bench", "benchtime", "mod", "o", "coverpkg", "covermode", "coverprofile",
	"ldflags", "gcflags", "asmflags", "toolexec", "overlay", "shuffle", "vet", "fuzz",
	"fuzztime", "fuzzminimizetime", "blockprofile", "cpuprofile", "memprofile", "mutexprofile",
	"outputdir", "trace", "pkgdir", "modfile", "C", "list", "blockprofilerate",
	"memprofilerate", "mutexprofilefraction", "pgo", "buildmode", "compiler", "gccgoflags",
	"installsuffix",
}

// positions returns the indexes of the package arguments, which end at "-args".
func positions(args []string) []int {
	var out []int
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "-args" {
			break
		}
		if !strings.HasPrefix(a, "-") {
			out = append(out, i)
			continue
		}
		name, _, hasValue := strings.Cut(strings.TrimLeft(a, "-"), "=")
		if !hasValue && slices.Contains(ValueFlags, name) {
			i++
		}
	}
	return out
}

// MissingOnBase returns the package arguments that hold Go source under
// callerDir but not under baseDir, and whether those are all the packages named.
func MissingOnBase(callerDir, baseDir string, args []string) (missing []string, all bool) {
	named := positions(args)
	for _, i := range named {
		rel, ok := relativeDir(callerDir, args[i])
		if !ok {
			continue
		}
		rel, deep := strings.CutSuffix(rel, "/...")
		if hasGoSource(filepath.Join(callerDir, rel), deep) && !hasGoSource(filepath.Join(baseDir, rel), deep) {
			missing = append(missing, args[i])
		}
	}
	return missing, len(missing) > 0 && len(missing) == len(named)
}

// Drop returns args without the package arguments listed in missing. A flag
// value that reads the same stays.
func Drop(args, missing []string) []string {
	out := slices.Clone(args)
	for _, i := range slices.Backward(positions(args)) {
		if slices.Contains(missing, args[i]) {
			out = slices.Delete(out, i, i+1)
		}
	}
	return out
}

// heavyDirs are the folders, from the repo root, whose tests load the machine as
// much as a whole repo's. The list is the same in every repository.
var heavyDirs = []string{"server", "testutil/gxfixture"}

// filtered reports whether args select tests with -run, before any "-args".
func filtered(args []string) bool {
	if end := slices.Index(args, "-args"); end >= 0 {
		args = args[:end]
	}
	return slices.ContainsFunc(args, func(a string) bool {
		name, _, _ := strings.Cut(strings.TrimLeft(a, "-"), "=")
		return strings.HasPrefix(a, "-") && (name == "run" || name == "test.run")
	})
}

// Heavy reports whether go test run in dir, without -run, names a "..." pattern
// or a package in one of the heavy folders of the repo at root. No package
// argument names dir.
func Heavy(root, dir string, args []string) bool {
	if filtered(args) {
		return false
	}
	named := positions(args)
	var folders []string
	if len(named) == 0 {
		folders = []string{dir}
	}
	for _, i := range named {
		if strings.Contains(args[i], "...") {
			return true
		}
		if filepath.IsAbs(args[i]) {
			folders = append(folders, args[i])
		} else if rel, ok := relativeDir(dir, args[i]); ok {
			folders = append(folders, filepath.Join(dir, rel))
		}
	}
	return slices.ContainsFunc(folders, func(folder string) bool {
		rel, err := filepath.Rel(root, folder)
		rel = filepath.ToSlash(rel)
		return err == nil && slices.ContainsFunc(heavyDirs, func(heavy string) bool {
			return rel == heavy || strings.HasPrefix(rel, heavy+"/")
		})
	})
}

// relativeDir reads arg as a directory relative to dir: a relative path, or an
// import path inside dir's module. Either may end in "/...".
func relativeDir(dir, arg string) (string, bool) {
	if first, _, _ := strings.Cut(arg, "/"); first == "." || first == ".." {
		return arg, true
	}
	root, module := findModule(dir)
	rest, inside := strings.CutPrefix(arg, module)
	if module == "" || !inside || rest != "" && !strings.HasPrefix(rest, "/") {
		return "", false
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", false
	}
	up, err := filepath.Rel(abs, root)
	if err != nil {
		return "", false
	}
	// Not filepath.Join, which would read "/..." as a parent directory.
	return up + rest, true
}

// findModule returns the directory and module path of the nearest go.mod at or
// above dir.
func findModule(dir string) (root, module string) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return "", ""
	}
	for {
		data, err := os.ReadFile(filepath.Join(root, "go.mod"))
		if err == nil {
			for line := range strings.Lines(string(data)) {
				if f := strings.Fields(line); len(f) >= 2 && f[0] == "module" {
					return root, strings.Trim(f[1], `"`)
				}
			}
			return root, ""
		}
		if filepath.Dir(root) == root {
			return "", ""
		}
		root = filepath.Dir(root)
	}
}

// hasGoSource reports whether dir, or with deep any directory below it that a
// "..." pattern reads, holds a Go file.
func hasGoSource(dir string, deep bool) bool {
	found := false
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return nil
		}
		name := d.Name()
		ignored := strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_")
		if d.IsDir() {
			if !deep || ignored || name == "testdata" || name == "vendor" {
				return filepath.SkipDir
			}
		} else if !ignored && strings.HasSuffix(name, ".go") {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found
}
