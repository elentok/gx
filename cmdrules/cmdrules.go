// Package cmdrules holds the shell command rules gx enforces in more than one
// place: the guard-bash hook refuses a command an agent runs, and the claim
// lint refuses one a ticket tells its agent to run. It imports only the standard
// library.
package cmdrules

import (
	"regexp"
	"strings"
)

const (
	// envPrefix is env assignments, `time` and `timeout N` before a command.
	envPrefix = `(?:(?:[A-Za-z_]\w*=\S*|time|timeout[ \t]+\S+)[ \t]+)*`
	// commandStart matches a command position: the start of a line or after a
	// separator. A search for the words of a command is therefore not a match.
	commandStart = `(?m)(?:^|[;&|(])[ \t]*` + envPrefix
	// pnpmFlags matches pnpm and the global flags before its subcommand.
	pnpmFlags = `pnpm(?:[ \t]+(?:(?:-C|-F|--dir|--filter)[ \t]+\S+|-[^\s;&|]+))*`
)

var (
	// pipedBrief matches `gx brief ...` or `gx check ...` piped into tail, head
	// or cut. The span before the pipe stops at command separators but keeps
	// `2>&1` and `&>`.
	pipedBrief = regexp.MustCompile(`\bgx\s+(?:-\S+\s+)*(?:brief|check)\b(?:[^\n|&;]|>&|&>)*\|\s*(?:tail|head|cut)\b`)
	// pnpmE2E matches a pnpm run of the `e2e` package script.
	pnpmE2E = regexp.MustCompile(commandStart + pnpmFlags +
		`(?:[ \t]+run(?:-script)?(?:[ \t]+-[^\s;&|]+)*)?[ \t]+e2e(?:$|[\s;&|)<>])`)
	// packageBin matches a command that runs a package binary, with at least one
	// argument: the bare name is a mention, not a command.
	packageBin = regexp.MustCompile(commandStart + `(npx|bunx|` + pnpmFlags + `[ \t]+(?:dlx|exec))[ \t]+[^\s;&|]`)
	// cdRunner matches a `cd` that a test or build runner follows.
	cdRunner = regexp.MustCompile(commandStart + `cd[ \t]+[^\s;&|]+[ \t]*(?:&&|;)[ \t]*` + envPrefix +
		`(?:pnpm|npx|go[ \t]+test|make|gx[ \t]+brief)(?:$|[\s;&|)])`)
)

// PipedBrief reports whether command pipes gx brief or gx check into a command
// that clips its output.
func PipedBrief(command string) bool { return pipedBrief.MatchString(WithoutQuotedText(command)) }

// PnpmE2E reports whether command runs the pnpm `e2e` script.
func PnpmE2E(command string) bool { return pnpmE2E.MatchString(WithoutQuotedText(command)) }

// PushWithoutRefspec reports whether command runs `git push` without both a
// remote and a refspec. With push.default=matching such a push publishes every
// branch that has a remote twin, main included. `--all` and `--mirror` are
// explicit, so they pass.
func PushWithoutRefspec(command string) bool {
	for _, words := range SimpleCommands(WithoutHeredocBodies(command)) {
		words = WithoutCommandPrefixes(words)
		if len(words) < 2 || Unquote(words[0]) != "git" {
			continue
		}
		i := 1
		for i < len(words) {
			w := Unquote(words[i])
			if w == "-C" || w == "-c" || w == "--git-dir" || w == "--work-tree" || w == "--namespace" {
				i += 2
			} else if strings.HasPrefix(w, "-") {
				i++
			} else {
				break
			}
		}
		if i >= len(words) || Unquote(words[i]) != "push" {
			continue
		}
		positional := 0
		for _, w := range words[i+1:] {
			w = Unquote(w)
			if w == "--all" || w == "--mirror" {
				positional = 2
				break
			}
			if !strings.HasPrefix(w, "-") {
				positional++
			}
		}
		if positional < 2 {
			return true
		}
	}
	return false
}

// BannedInTicket says why a ticket may not tell its agent to run command, or ""
// when it may. The `cd` rule comes first: its fix also rewrites the runner.
func BannedInTicket(command string) string {
	bare := WithoutQuotedText(command)
	switch {
	case cdRunner.MatchString(bare):
		return "banned command (cd before a runner leaves the shell in another folder): write `gx brief -C <dir> ...`"
	case packageBin.MatchString(bare):
		return "banned command (npx, bunx, pnpm dlx or pnpm exec): write `gx brief` or a package script"
	case PnpmE2E(command):
		return "banned command (the pnpm e2e script drops its filter): write `gx brief -C <web dir> playwright <file> <flow numbers>`"
	case PipedBrief(command):
		return "banned command (gx brief and gx check take no clipping pipe into tail, head or cut)"
	}
	return ""
}

// WithoutQuotedText empties quoted strings, keeping the quotes. A ">" inside
// one (a commit trailer ending in `<noreply@x.com>"`) is not a redirect, while
// `> "file"` still reads as one. A quote that never closes (an apostrophe in
// prose) makes the pairing unreliable, so the command comes back unstripped and
// the caller fails closed.
func WithoutQuotedText(command string) string {
	var out strings.Builder
	var open rune
	escaped := false
	for _, r := range command {
		switch {
		case escaped:
			escaped = false
			if open == 0 {
				out.WriteRune(r)
			}
		case r == '\\' && open != '\'':
			escaped = true
			if open == 0 {
				out.WriteRune(r)
			}
		case open == 0 && (r == '"' || r == '\''):
			open = r
			out.WriteRune(r)
		case open != 0 && r == open:
			open = 0
			out.WriteRune(r)
		case open == 0:
			out.WriteRune(r)
		}
	}
	if open != 0 {
		return command
	}
	return out.String()
}
