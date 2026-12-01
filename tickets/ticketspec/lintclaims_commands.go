package ticketspec

import (
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/cmdrules"
)

// A quoted command is checked here instead of by a dry run: that it is not
// banned, and that the tests, packages, files and flows it names exist.

// commandSpanClaims reads the claims a command span makes beyond the gx command
// itself.
func commandSpanClaims(span string) []Claim {
	var claims []Claim
	if reason := cmdrules.BannedInTicket(span); reason != "" {
		claims = append(claims, Claim{Kind: ClaimBanned, Text: span, Reason: reason})
	}
	words := shellWords(span)
	var dir string
	switch {
	case len(words) > 2 && words[0] == "go" && words[1] == "test":
		return append(claims, goTestClaims(span, "", words[2:])...)
	case len(words) < 3 || words[0] != "gx" || words[1] != "brief":
		return claims
	}
	words = words[2:]
	if len(words) > 2 && words[0] == "-C" {
		dir, words = words[1], words[2:]
	}
	tool, args := words[0], words[1:]
	switch tool {
	case "go-test":
		claims = append(claims, goTestClaims(span, dir, args)...)
	case "go-build", "go-vet":
		claims = append(claims, packageClaims(span, dir, args)...)
	case "vitest":
		for _, a := range positional(args) {
			if concrete(a) && (strings.Contains(a, "/") || hasKnownExt(a)) {
				claims = append(claims, pathClaim(span, path.Join(dir, a)))
			}
		}
	case "playwright":
		for _, a := range positional(args) {
			if n, err := strconv.Atoi(a); err == nil {
				claims = append(claims, Claim{Kind: ClaimFlow, Text: "flow " + a + " in `" + span + "`", Flow: n})
			} else if dir != "" && concrete(a) && strings.HasSuffix(a, ".e2e.ts") {
				if !strings.Contains(a, "/") {
					a = path.Join("e2e", a)
				}
				claims = append(claims, pathClaim(span, path.Join(dir, a)))
			}
		}
	}
	return claims
}

// goTestClaims reads the -run patterns and the ./ package arguments of a Go test
// command's arguments.
func goTestClaims(span, dir string, args []string) []Claim {
	var claims []Claim
	for i, a := range args {
		flag, value, joined := strings.Cut(a, "=")
		if flag != "-run" && flag != "-list" {
			continue
		}
		if !joined {
			if i+1 >= len(args) {
				continue
			}
			value = args[i+1]
		}
		// `^$` runs no test on purpose, and `.` matches them all.
		if value != "^$" && value != "." && !strings.ContainsAny(value, "<{") {
			claims = append(claims, Claim{Kind: ClaimTestPattern, Text: span, Pattern: value})
		}
	}
	return append(claims, packageClaims(span, dir, args)...)
}

func packageClaims(span, dir string, args []string) []Claim {
	var claims []Claim
	for _, a := range args {
		if !strings.HasPrefix(a, "./") || !concrete(a) {
			continue
		}
		if pkg := path.Join(dir, strings.TrimSuffix(a, "...")); pkg != "." {
			claims = append(claims, pathClaim(span, pkg))
		}
	}
	return claims
}

func pathClaim(span, file string) Claim {
	return Claim{Kind: ClaimPath, Text: "`" + file + "` in `" + span + "`", File: file}
}

// concrete reports whether arg names one thing: no placeholder, glob or variable.
func concrete(arg string) bool {
	return !strings.ContainsAny(arg, "<>*$~{}")
}

// valueFlags are the tool flags whose next argument is their value.
var valueFlags = []string{"-g", "--grep", "--base", "--against", "--repeat-each", "--workers", "--retries", "--timeout", "--project", "-t", "--testNamePattern", "--environment", "--config", "-c"}

// positional drops the flags, the values of valueFlags and everything from a
// shell operator on.
func positional(args []string) []string {
	var out []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case strings.ContainsAny(a, "|&;>"):
			return out
		case slices.Contains(valueFlags, a):
			i++
		case !strings.HasPrefix(a, "-"):
			out = append(out, a)
		}
	}
	return out
}

// shellWords splits a command into words, keeping a quoted string as one word
// without its quotes.
func shellWords(command string) []string {
	var words []string
	var cur strings.Builder
	var open rune
	started := false
	flush := func() {
		if started {
			words = append(words, cur.String())
		}
		cur.Reset()
		started = false
	}
	for _, r := range command {
		switch {
		case open != 0 && r == open:
			open = 0
		case open != 0:
			cur.WriteRune(r)
		case r == '"' || r == '\'':
			open, started = r, true
		case r == ' ' || r == '\t':
			flush()
		default:
			cur.WriteRune(r)
			started = true
		}
	}
	flush()
	return words
}
