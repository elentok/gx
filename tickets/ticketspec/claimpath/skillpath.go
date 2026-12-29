package claimpath

import "strings"

// SkillPath returns the path from the repo root of a short skill path
// ("gx-x/y.md", the way skills link to each other). ok is false for any other
// path, and for one that exists as written.
func SkillPath(root, path string) (full string, ok bool) {
	full = "skills/" + path
	ok = strings.HasPrefix(path, "gx-") && strings.Contains(path, "/") &&
		!exists(Resolve(root, path)) && exists(Resolve(root, full))
	return full, ok
}
