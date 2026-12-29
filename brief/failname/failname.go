// Package failname holds the names brief gives to failures that are not tests,
// so that each is written once and can be told apart from a test name.
package failname

import (
	"regexp"
	"strconv"
	"strings"
)

// The words after the location in the name of a package or file that fails as
// a whole, and the name of an error that no vitest test carries.
const (
	BuildFailed   = "build failed"
	PackageFailed = "package failed"
	FileFailed    = "file failed"
	Unhandled     = "vitest unhandled errors"
)

// ErrorCount names the type or compile errors of one file.
func ErrorCount(n int) string {
	if n == 1 {
		return "1 error"
	}
	return strconv.Itoa(n) + " errors"
}

var (
	// wholeRe matches "<package> <label>" and "<file> file failed". A test name
	// may end in the same words, but not right after a package or a file.
	wholeRe      = regexp.MustCompile(`^([^ ]+ (` + BuildFailed + `|` + PackageFailed + `)|.*\.[cm]?[jt]sx? ` + FileFailed + `)$`)
	nodeTestRe   = regexp.MustCompile(`\.[cm]?[jt]sx?\.`)
	errorCountRe = regexp.MustCompile(`\.(1 error|[0-9]+ errors)$`)
)

// IsTest reports whether a failed name is a test's. It takes the name alone,
// because check records keep failed names without the tool.
func IsTest(name string) bool {
	if name == Unhandled || errorCountRe.MatchString(name) {
		return false
	}
	// A node test name holds "<file>.ts.", which no package path does.
	return !wholeRe.MatchString(name) || (nodeTestRe.MatchString(name) && !strings.HasSuffix(name, " "+FileFailed))
}
