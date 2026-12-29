// Package mockmisses checks the mock files a ticket's "## Mock check" names.
package mockmisses

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/tickets/schema"
)

const (
	mockCheckSection  = "Mock check"
	mockStatesSection = "Mock states"
	// ticketsRootExpr is how a ticket body names the project's ticket dir.
	ticketsRootExpr = "$(gx tickets root)"
	// rootToken stands for ticketsRootExpr while a line is cut into words.
	rootToken = "\x00root"
)

var (
	// mockFileLine captures the value of a "Mock file:" line: a backticked
	// span, a <placeholder>, or else the first word.
	mockFileLine = regexp.MustCompile("Mock file:\\**\\s*(?:`([^`]+)`|(<[^>]*>)|([^\\s`,;]+))")
	mockWord     = regexp.MustCompile("[^\\s`'\"(),;\\[\\]*]+")
)

// Removed reports whether a part that state of the mock file lacks is no miss.
// width is empty for an old-form line, which gives none.
type Removed func(file, state, width, part string) bool

// AnyPart lets every missing part by. A claim uses it: the Agent finishes the
// ticket and leaves such a part to the mock review.
func AnyPart(_, _, _, _ string) bool { return true }

// Misses reports each mock file that body's "## Mock check" and "## Mock
// states" sections name and that does not exist or cannot be checked, and each
// state and part those files lack. projectDir is that of the ticket
// holding body, and mapName the map whose mocks its epic builds. A nil removed
// lets no part by.
func Misses(projectDir, mapName, body string, removed Removed) []string {
	if removed == nil {
		removed = func(_, _, _, _ string) bool { return false }
	}
	var misses []string
	for _, section := range []string{mockCheckSection, mockStatesSection} {
		var refs []string
		for line := range strings.Lines(schema.Section(body, section)) {
			for _, ref := range mockRefs(strings.ReplaceAll(line, ticketsRootExpr, rootToken)) {
				if !slices.Contains(refs, ref) {
					refs = append(refs, ref)
				}
			}
		}
		var files []string
		for _, ref := range refs {
			path := mockPath(projectDir, ref)
			info, err := os.Stat(path)
			if err == nil && !info.IsDir() {
				files = append(files, path)
				continue
			}
			named := path
			if strings.HasPrefix(ref, "<") {
				named = ref // an unfilled placeholder reads best as written
			}
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				// The file may well be there, so do not call it missing.
				if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
					err = pathErr.Err // the path is already named
				}
				misses = append(misses, fmt.Sprintf("## %s names a mock %s that cannot be checked (%v)", section, named, err))
				continue
			}
			detail := "there is no file at this path"
			if want := expectedMockPath(projectDir, mapName, ref); want != named {
				detail = "expected " + want
			}
			misses = append(misses, fmt.Sprintf("## %s names a missing mock %s (%s)", section, named, detail))
		}
		if section == mockCheckSection {
			misses = append(misses, nameMisses(projectDir, schema.Section(body, section), files, removed)...)
		}
	}
	return misses
}

// mockRefs is the mock references of one line: the value of a "Mock file:"
// line, and every path under a mocks/ directory.
func mockRefs(line string) []string {
	var refs []string
	if m := perStateUnit.FindStringSubmatch(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "-"))); m != nil {
		return []string{trimRef(m[1])}
	}
	if m := mockFileLine.FindStringSubmatch(line); m != nil {
		refs = append(refs, trimRef(m[1]+m[2]+m[3]))
		line = strings.Replace(line, m[0], "", 1)
	}
	for _, word := range mockWord.FindAllString(line, -1) {
		word = trimRef(word)
		// A bare "mocks/" is prose about the directory, and a URL is not a path.
		if !strings.Contains("/"+word, "/mocks/") || strings.HasSuffix(word, "/") || strings.Contains(word, "://") {
			continue
		}
		refs = append(refs, word)
	}
	return refs
}

// trimRef drops a state anchor and sentence punctuation from a reference.
func trimRef(ref string) string {
	ref, _, _ = strings.Cut(ref, "#")
	return strings.TrimRight(strings.TrimSpace(ref), ".:")
}

// mockPath resolves a reference to a file path; a relative one is relative to
// projectDir.
func mockPath(projectDir, ref string) string {
	ref = strings.ReplaceAll(ref, rootToken, projectDir)
	if rest, ok := strings.CutPrefix(ref, "~/"); ok {
		if home, err := config.DirsFrom(os.Environ()).Home(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	if filepath.IsAbs(ref) {
		return filepath.Clean(ref)
	}
	return filepath.Join(projectDir, ref)
}

// expectedMockPath is where ref's file belongs: in the mocks dir of the map,
// unless only another epic of the project holds a file of that name.
func expectedMockPath(projectDir, mapName, ref string) string {
	name := filepath.Base(ref)
	if strings.HasSuffix(name, ">") {
		name = "<file name>"
	}
	want := filepath.Join(projectDir, mapName, "mocks", name)
	if isFile(want) {
		return want
	}
	entries, err := os.ReadDir(projectDir)
	if err != nil {
		return want
	}
	for _, e := range entries {
		if other := filepath.Join(projectDir, e.Name(), "mocks", name); isFile(other) {
			return other
		}
	}
	return want
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
