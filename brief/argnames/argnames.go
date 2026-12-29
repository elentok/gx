// Package argnames reads the test files and test names a tool's arguments name.
package argnames

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Absent is what a command line names that the base of a base run lacks.
type Absent struct {
	// Names are the missing test files or packages, and All whether those are
	// all that the command line names.
	Names []string
	All   bool
	// Message is printed before each name.
	Message string
	// Args are the args to run on the base.
	Args []string
}

// Missing returns the test files that exist under callerDir but not under
// baseDir, each looked up in subdirs of the two, and whether those are all of
// files. It leaves Message and Args unset.
func Missing(callerDir, baseDir string, files []string, subdirs ...string) Absent {
	var missing []string
	exists := func(dir, file string) bool {
		for _, sub := range subdirs {
			if _, err := os.Stat(filepath.Join(dir, sub, file)); err == nil {
				return true
			}
		}
		return false
	}
	for _, file := range files {
		if exists(callerDir, file) && !exists(baseDir, file) {
			missing = append(missing, file)
		}
	}
	return Absent{Names: missing, All: len(missing) > 0 && len(missing) == len(files)}
}

// TestFiles returns the args that name a test file holding one of the markers,
// without a ":line" suffix. Other positionals are filters, not paths.
func TestFiles(args []string, markers ...string) []string {
	var files []string
	for _, a := range args {
		file, _, _ := strings.Cut(a, ":")
		if strings.HasPrefix(a, "-") {
			continue
		}
		for _, m := range markers {
			if strings.Contains(filepath.Base(file), m) {
				files = append(files, file)
				break
			}
		}
	}
	return files
}

// FlagValues returns the values of the named flags, written `name value` or
// `name=value`.
func FlagValues(args []string, names ...string) []string {
	var values []string
	for i, a := range args {
		name, value, joined := strings.Cut(a, "=")
		if !slices.Contains(names, name) {
			continue
		}
		if !joined && i+1 < len(args) {
			value = args[i+1]
		}
		values = append(values, value)
	}
	return values
}

// MinTitleName keeps a pattern such as `2\.` from matching every follow-up.
const MinTitleName = 4

// TitleNames reads the plain titles of title patterns: each alternative without
// its anchors, groups and escapes.
func TitleNames(patterns []string) []string {
	var names []string
	for _, p := range patterns {
		for _, alt := range strings.Split(p, "|") {
			if name := strings.ReplaceAll(strings.Trim(alt, "^$()"), `\`, ""); len(name) >= MinTitleName {
				names = append(names, name)
			}
		}
	}
	return names
}
