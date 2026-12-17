// Package builtin holds the one rule that says which projects gx made itself.
// It is a leaf so both server/index and server/projects can call it.
package builtin

// Scratch is the built-in repo-less project's name.
const Scratch = "scratch"

// Outbox is the name of the project evolve findings are filed in.
const Outbox = "gx"

// Is reports whether a project is built-in: scratch, or the outbox project
// when it has no VCS. A real git repo registered as "gx" is not built-in.
func Is(name string, vcsNone bool) bool {
	return name == Scratch || (name == Outbox && vcsNone)
}
