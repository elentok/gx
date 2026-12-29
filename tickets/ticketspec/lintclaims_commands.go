package ticketspec

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/cmdrules"
	"github.com/elentok/gx/tickets/ticketspec/repowalk"
)

// A quoted command is checked here instead of by a dry run: that it is not
// banned, and that the tests, packages, files and flows it names exist.

var (
	// proseLabelRe matches what may stand before a command on a prose line: a
	// list marker, a checkbox and a "Run:" label.
	proseLabelRe = regexp.MustCompile(`(?i)^[ \t]*(?:(?:[-*+]|\d+[.)])[ \t]+)?(?:\[[ x]\][ \t]+)?(?:(?:scoped[ \t]+)?run:[ \t]*)?`)
	// proseCommandRe matches a line that starts with a word a banned command can
	// start with.
	proseCommandRe = regexp.MustCompile(`^(?:(?:[A-Za-z_]\w*=\S*|time|timeout[ \t]+\S+)[ \t]+)*(?:npx|bunx|pnpm|cd|gx)[ \t]`)
)

// bannedClaims finds the banned commands in the code spans of content and on the
// prose lines that start with one. Every fenced block is skipped, ```text too,
// so a ticket can quote evidence.
func bannedClaims(content, section string) []Claim {
	var claims []Claim
	add := func(command string) {
		if reason := cmdrules.BannedInTicket(command); reason != "" {
			claims = append(claims, Claim{Kind: ClaimBanned, Text: command, Section: section, Reason: reason})
		}
	}
	for fl := range fenceLines(content) {
		if fl.InFence {
			continue
		}
		for _, m := range inlineSpanRe.FindAllStringSubmatch(fl.Text, -1) {
			add(strings.TrimSpace(m[1]))
		}
		prose := inlineSpanRe.ReplaceAllString(fl.Text, " ")
		prose = strings.TrimSpace(prose[len(proseLabelRe.FindString(prose)):])
		if proseCommandRe.MatchString(prose) {
			add(prose)
		}
	}
	return claims
}

// commandSpanClaims reads the names the `go test` and `gx brief` commands of a
// span assert.
func commandSpanClaims(span string) []Claim {
	var claims []Claim
	for _, words := range cmdrules.SimpleCommands(span) {
		claims = append(claims, simpleCommandClaims(span, words)...)
	}
	return claims
}

// simpleCommandClaims takes one command's words with their quotes.
func simpleCommandClaims(span string, raw []string) []Claim {
	words := make([]string, len(raw))
	for i, w := range raw {
		words[i] = cmdrules.Unquote(w)
	}
	switch {
	case len(words) > 2 && words[0] == "go" && words[1] == "test":
		return goTestClaims(span, "", words[2:])
	case len(words) < 3 || words[0] != "gx" || words[1] != "brief":
		return nil
	}
	start := 2
	var dir string
	if len(words) > 4 && words[2] == "-C" {
		dir, start = words[3], 4
	}
	tool, args, rawArgs := words[start], words[start+1:], raw[start+1:]
	var claims []Claim
	switch tool {
	case "go-test":
		return goTestClaims(span, dir, args)
	case "go-build", "go-vet":
		return packageClaims(span, dir, args)
	case "vitest":
		for _, a := range positional(rawArgs) {
			if concrete(a) && (strings.Contains(a, "/") || hasKnownExt(a)) {
				claims = append(claims, pathClaim(span, path.Join(dir, a)))
			}
		}
	case "playwright":
		for _, a := range positional(rawArgs) {
			if n, err := strconv.Atoi(a); err == nil {
				claims = append(claims, Claim{Kind: ClaimFlow, Text: "flow " + a + " in `" + span + "`", Flow: n, InCommand: true})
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
			claims = append(claims, Claim{Kind: ClaimTestPattern, Text: span, Pattern: value, InCommand: true})
		}
	}
	for _, tree := range repowalk.TreeArgs(dir, args) {
		claims = append(claims, Claim{Kind: ClaimWideTree, Text: span, File: tree, InCommand: true})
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
	return Claim{Kind: ClaimPath, Text: "`" + file + "` in `" + span + "`", File: file, InCommand: true}
}

// concrete reports whether arg names one thing: no placeholder, glob or variable.
func concrete(arg string) bool {
	return !strings.ContainsAny(arg, "<>*$~{}")
}

// valueFlags are the tool flags whose next argument is their value.
var valueFlags = []string{"-g", "--grep", "--base", "--against", "--repeat-each", "--workers", "--retries", "--timeout", "--project", "-t", "--testNamePattern", "--environment", "--config", "-c"}

// positional takes words with their quotes, and returns them unquoted without
// the flags, the values of valueFlags and everything from a redirect on.
func positional(raw []string) []string {
	var out []string
	for i := 0; i < len(raw); i++ {
		if strings.ContainsAny(cmdrules.WithoutQuotedText(raw[i]), "<>") {
			return out
		}
		switch a := cmdrules.Unquote(raw[i]); {
		case slices.Contains(valueFlags, a):
			i++
		case !strings.HasPrefix(a, "-"):
			out = append(out, a)
		}
	}
	return out
}
