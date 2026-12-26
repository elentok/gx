package skilltext

import (
	"fmt"
	"os"
	"testing"
)

var (
	readFile            = ReadFile
	normalizeSpace      = NormalizeSpace
	bundleMarkdownFiles = MarkdownFiles
	collapseSpace       = NormalizeSpace
	requirePhrases      = RequirePhrases
	sectionAfter        = SectionAfter
	designStep          = DesignStep
	designAll           = DesignAll
)

// TestMain runs the tests from the bundle directory, so they name skill files
// by their bundle path.
func TestMain(m *testing.M) {
	if err := os.Chdir(".."); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}
