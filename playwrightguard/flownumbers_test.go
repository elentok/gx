package playwrightguard

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

var (
	flowTitle = regexp.MustCompile("(?m)^\\s*test(?:\\.describe)?\\(\\s*[\"'`]([^\"'`\\n]*)")
	// A title starts with its number, and may add more after "; " or "and ".
	flowNumber   = regexp.MustCompile(`(?:^|; |\band )(\d+)\.`)
	catalogEntry = regexp.MustCompile(`\*\*(\d+)\. `)
)

// splitFlows maps a flow number to how many titles carry it, for the flows
// spread over several tests. Any other number allows one title.
var splitFlows = map[string]int{
	"75":  2,
	"154": 2,
	"155": 2,
	"158": 2,
	"234": 2,
	"249": 2,
}

// duplicateFlowNumbers returns one message per flow number used by two
// places. sources maps a file name to its text; a *.md name is read as the
// catalog (bold `**N. ` entries), anything else as a flow file.
func duplicateFlowNumbers(sources map[string]string) []string {
	// Flow files and the catalog are counted apart: each flow is meant to be
	// listed once in the catalog.
	flows := map[string][]string{}
	catalog := map[string][]string{}
	titles := map[string]int{}
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		src := sources[name]
		if strings.HasSuffix(name, ".md") {
			for _, m := range catalogEntry.FindAllStringSubmatch(src, -1) {
				catalog[m[1]] = append(catalog[m[1]], name)
			}
			continue
		}
		for _, t := range flowTitle.FindAllStringSubmatch(src, -1) {
			for _, m := range flowNumber.FindAllStringSubmatch(t[1], -1) {
				titles[m[1]]++
				if !slices.Contains(flows[m[1]], name) {
					flows[m[1]] = append(flows[m[1]], name)
				}
			}
		}
	}
	var found []string
	for num, files := range flows {
		if len(files) > 1 {
			found = append(found, fmt.Sprintf("flow number %s is used in %s", num, strings.Join(files, " and ")))
		} else if titles[num] > max(1, splitFlows[num]) {
			found = append(found, fmt.Sprintf("flow number %s is used by %d tests in %s: renumber the new flow, "+
				"or add the number to splitFlows when the tests really are one flow", num, titles[num], files[0]))
		}
	}
	// A flow split over several tests in one file is listed once per test.
	for num, entries := range catalog {
		if len(entries) > max(1, titles[num]) {
			found = append(found, fmt.Sprintf("flow number %s is listed %d times in %s", num, len(entries), entries[0]))
		}
	}
	sort.Strings(found)
	return found
}

func TestFlowNumbersFindClashes(t *testing.T) {
	got := duplicateFlowNumbers(map[string]string{
		"a.e2e.ts": "test(\"81. Tray popover (and 82. Tray offline)\", async () => {})\n  test(\"260. One\", async () => {})",
		"b.e2e.ts": "test(\"155. A; 159. /exit\", async () => {})\ntest(\"82. Again\", async () => {})",
	})
	want := []string{"flow number 82 is used in a.e2e.ts and b.e2e.ts"}
	if !slices.Equal(got, want) {
		t.Errorf("duplicateFlowNumbers = %q, want %q", got, want)
	}
}

func TestFlowNumbersFindRepeatsInOneFile(t *testing.T) {
	// 75 and 154 are declared in splitFlows with two titles each.
	got := duplicateFlowNumbers(map[string]string{
		"a.e2e.ts": "test(\"2. Epic\", f)\ntest(\"2. PWA\", f)\n" +
			"test(\"75. Part one\", f)\ntest(\"75. Part two\", f)\n" +
			"test(\"154. One\", f)\ntest(\"154. Two\", f)\ntest(\"154. Three\", f)",
	})
	want := []string{
		"flow number 154 is used by 3 tests in a.e2e.ts: renumber the new flow, " +
			"or add the number to splitFlows when the tests really are one flow",
		"flow number 2 is used by 2 tests in a.e2e.ts: renumber the new flow, " +
			"or add the number to splitFlows when the tests really are one flow",
	}
	if !slices.Equal(got, want) {
		t.Errorf("duplicateFlowNumbers = %q, want %q", got, want)
	}
}

func TestFlowNumbersAreUnique(t *testing.T) {
	files, err := filepath.Glob("../webui/e2e/*.e2e.ts")
	if err != nil || len(files) == 0 {
		t.Fatalf("no flow files found: %v", err)
	}
	sources := map[string]string{}
	for _, path := range append(files, "../webui/e2e/CATALOG.md") {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		sources[filepath.Base(path)] = string(src)
	}
	for _, msg := range duplicateFlowNumbers(sources) {
		t.Error(msg)
	}
}
