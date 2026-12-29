// Package flowcatalog reads the flow numbers of the e2e flow catalog.
package flowcatalog

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	// A flow's bold title starts with its number, sometimes after a file name;
	// every "N." inside it is a flow the entry holds.
	titleRe  = regexp.MustCompile("\\*\\*(?:`[^`\n]+`:? )?(\\d+\\.(?:\\s[^*]*)?)\\*\\*")
	numberRe = regexp.MustCompile(`\b(\d+)\.(?:\s|$)`)
	// Absorbed flows are listed in "(+63, 28)" or "(and 62. Name)", some of
	// them in a step line outside any title.
	absorbedRe     = regexp.MustCompile(`\((?:\+|and )\d+[^()]*\)`)
	absorbedItemRe = regexp.MustCompile(`(?:\(and |\(\+|\+|, )(\d+)\b`)
	codeSpanRe     = regexp.MustCompile("`[^`\n]+`")
)

// Load returns the flow numbers in webui/e2e/CATALOG.md, or nil when the catalog
// does not exist.
func Load(root string) map[int]bool {
	data, err := os.ReadFile(filepath.Join(root, "webui", "e2e", "CATALOG.md"))
	if err != nil {
		return nil
	}
	text := string(data)
	flows := map[int]bool{}
	add := func(re *regexp.Regexp, s string) {
		for _, m := range re.FindAllStringSubmatch(s, -1) {
			n, _ := strconv.Atoi(m[1])
			flows[n] = true
		}
	}
	for _, m := range titleRe.FindAllStringSubmatch(text, -1) {
		add(numberRe, m[1])
	}
	// A code span such as `(+1 more)` quotes UI text, not a flow.
	for _, group := range absorbedRe.FindAllString(codeSpanRe.ReplaceAllString(text, " "), -1) {
		add(absorbedItemRe, group)
	}
	return flows
}

// Nearest lists up to 3 catalog flows below n and 3 above it, ascending. n must
// not be in flows.
func Nearest(flows map[int]bool, n int) string {
	all := slices.Sorted(maps.Keys(flows))
	i, _ := slices.BinarySearch(all, n)
	var near []string
	for _, f := range all[max(i-3, 0):min(i+3, len(all))] {
		near = append(near, strconv.Itoa(f))
	}
	return strings.Join(near, ", ")
}
