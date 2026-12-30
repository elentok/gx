package gooutput

import (
	"regexp"
	"slices"
	"strings"
)

// testFunc matches a dump line of a top-level test function or its closure, and
// not of a method that only has such a name.
var testFunc = regexp.MustCompile(`^(?:[^ \t]*/)?[^./ \t]+\.(?:Test|Benchmark|Fuzz)(?:[^a-z.( \[][^.( \[]*)?[.(\[]`)

// QuitDump starts the goroutine dump of a test binary killed with SIGQUIT.
const QuitDump = "SIGQUIT: quit"

// HungPrefix starts the line that names a test killed for running too long.
const HungPrefix = "HUNG: "

// HungText is the failure text of the hung test: its HUNG line, the project
// frames of the goroutines that run it, and the last of what it printed.
func HungText(hungLine, test string, dump, output []string, clean func([]string) []string) []string {
	top, _, _ := strings.Cut(test, "/")
	text := []string{hungLine}
	for _, b := range goroutineBlocks(dump) {
		has := func(marks ...string) bool {
			return slices.ContainsFunc(b, func(l string) bool {
				return slices.ContainsFunc(marks, func(m string) bool { return strings.Contains(l, m) })
			})
		}
		// runCleanup catches a cleanup registered by a helper, whose closure does
		// not carry the test's name. One that names a test is that test's.
		if has("."+top+"(", "."+top+".") ||
			has("testing.(*common).runCleanup(") && !slices.ContainsFunc(b, testFunc.MatchString) {
			text = append(text, ProjectFrames(b)...)
		}
	}
	own := slices.DeleteFunc(slices.Clone(output), func(l string) bool { return l == hungLine })
	return append(text, lastOwnOutput(own, clean)...)
}

// goroutineBlocks splits a dump into its goroutines, each a block of lines that
// starts with "goroutine N [".
func goroutineBlocks(lines []string) [][]string {
	var blocks [][]string
	for _, l := range lines {
		if strings.HasPrefix(l, "goroutine ") {
			blocks = append(blocks, nil)
		}
		if len(blocks) > 0 {
			blocks[len(blocks)-1] = append(blocks[len(blocks)-1], l)
		}
	}
	return blocks
}
