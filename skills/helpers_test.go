package skills

import "github.com/elentok/gx/skills/skilltext"

// goPackageDir is the one directory of the bundle that holds Go code, not a skill.
const goPackageDir = "skilltext"

var (
	readFile       = skilltext.ReadFile
	normalizeSpace = skilltext.NormalizeSpace
	// bundleMarkdownFiles covers every markdown file in the bundle directory,
	// not just requiredFiles: a skill that isn't a required runtime file still
	// instructs an agent.
	bundleMarkdownFiles = skilltext.MarkdownFiles
)
