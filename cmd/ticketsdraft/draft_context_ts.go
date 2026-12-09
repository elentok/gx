package ticketsdraft

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// TypeScript has no declaration parser in the Go toolchain and none of the
// webui tools (tsc, vitest) answers "who uses this", so a symbol is found by
// its declaration line and usages come from rg. Both are labelled.

const maxSigLines = 12

func isTS(file string) bool { return strings.HasSuffix(file, ".ts") || strings.HasSuffix(file, ".tsx") }

var (
	tsModifiers = `(?:export\s+)?(?:default\s+)?(?:declare\s+)?`
	// tsBlockKinds declarations print as a block, cut at maxTypeLines.
	tsBlockKinds = `(?:(?:abstract\s+)?class|interface|type|(?:const\s+)?enum)`
	tsFuncRe     = `(?:async\s+)?function\*?\s+`
	tsVarRe      = `(?:const|let|var)\s+`
	tsPropsRe    = regexp.MustCompile(`\b([A-Z]\w*Props)\b`)
	tsHelperRe   = regexp.MustCompile(`^(?:export\s+)?(?:async\s+)?function\*?\s+(\w+)|^(?:export\s+)?const\s+(\w+)\s*(?::[^=]+)?=\s*(?:async\s*)?(?:\(|\w+\s*=>)`)
)

// tsDeclRe matches the head of a top-level declaration of name.
func tsDeclRe(name string) *regexp.Regexp {
	n := regexp.QuoteMeta(name)
	return regexp.MustCompile(`^` + tsModifiers + `(?:` + tsBlockKinds + `\s+` + n + `\b|` + tsFuncRe + n + `\b|` + tsVarRe + n + `\b)`)
}

func tsIsBlockHead(line string) bool {
	return regexp.MustCompile(`^` + tsModifiers + tsBlockKinds + `\s`).MatchString(line)
}

// tsDeclHead is the 1-based line and the head of the declaration of name in
// src: a function or arrow function without its body, a block kind (class,
// interface, type, enum) cut at maxTypeLines, a const up to its value's start.
// "Type.Method" matches a member of the class or interface Type. For a
// component, the declaration of its `...Props` type in the same file follows.
func tsDeclHead(src []byte, name string) (line int, text string, ok bool) {
	lines := strings.Split(string(src), "\n")
	typ, member, dotted := strings.Cut(name, ".")
	if !dotted {
		i := findTSLine(lines, 0, len(lines), tsDeclRe(name))
		if i < 0 {
			return 0, "", false
		}
		text = tsHead(lines, i)
		if m := tsPropsRe.FindStringSubmatch(text); m != nil && !tsIsBlockHead(lines[i]) {
			if j := findTSLine(lines, 0, len(lines), tsDeclRe(m[1])); j >= 0 && j != i {
				text += "\n" + tsHead(lines, j)
			}
		}
		return i + 1, text, true
	}
	start := findTSLine(lines, 0, len(lines), tsDeclRe(typ))
	if start < 0 {
		return 0, "", false
	}
	end := min(len(lines), start+tsBlockEnd(lines, start)+1)
	member = regexp.QuoteMeta(member)
	memberRe := regexp.MustCompile(`^\s+(?:(?:public|private|protected|static|readonly|abstract|async|override|get|set)\s+)*` + member + `\s*[(<?:=!]`)
	i := findTSLine(lines, start+1, end, memberRe)
	if i < 0 {
		return 0, "", false
	}
	return i + 1, strings.TrimSpace(tsSignature(lines, i)), true
}

func findTSLine(lines []string, from, to int, re *regexp.Regexp) int {
	for i := from; i < to; i++ {
		if re.MatchString(lines[i]) {
			return i
		}
	}
	return -1
}

// tsHead is the head of the declaration that starts at lines[i].
func tsHead(lines []string, i int) string {
	if !tsIsBlockHead(lines[i]) {
		return tsSignature(lines, i)
	}
	n := tsBlockEnd(lines, i) + 1
	out := lines[i : i+n]
	if len(out) > maxTypeLines {
		out = append(out[:maxTypeLines:maxTypeLines], "...")
	}
	return strings.Join(out, "\n")
}

// tsBlockEnd is the offset, from i, of the line that closes the declaration:
// braces balance and the line ends the statement. A declaration with no braces
// ends at its first line ending in `;`, or its first line.
func tsBlockEnd(lines []string, i int) int {
	depth, opened := 0, false
	for j := i; j < len(lines); j++ {
		depth += strings.Count(lines[j], "{") - strings.Count(lines[j], "}")
		opened = opened || strings.Contains(lines[j], "{")
		t := strings.TrimSpace(lines[j])
		if depth <= 0 && !opened && !tsContinues(lines, j) {
			return j - i
		}
		if depth <= 0 && (opened && strings.HasSuffix(t, "}") || strings.HasSuffix(t, ";") || strings.HasSuffix(t, "};")) {
			return j - i
		}
		if j-i > 400 {
			break
		}
	}
	return 0
}

// tsSignature is the declaration at lines[i] up to its body: it stops at the
// first `{`, `=>` or `;` outside parentheses and brackets, or after maxSigLines.
func tsSignature(lines []string, i int) string {
	var b strings.Builder
	depth := 0
	for j := i; j < len(lines) && j < i+maxSigLines; j++ {
		l := lines[j]
		for k := 0; k < len(l); k++ {
			switch c := l[k]; {
			case c == '(' || c == '[':
				depth++
			case c == ')' || c == ']':
				depth--
			case depth <= 0 && (c == '{' || c == ';'):
				return strings.TrimSpace(b.String())
			case depth <= 0 && c == '=' && k+1 < len(l) && l[k+1] == '>':
				return strings.TrimSpace(b.String()) + " =>"
			}
			b.WriteByte(l[k])
		}
		if depth <= 0 && !strings.HasSuffix(strings.TrimSpace(l), "=") && !strings.ContainsAny(l[max(0, len(l)-1):], ",:|&=") {
			return strings.TrimSpace(b.String())
		}
		b.WriteByte('\n')
	}
	return strings.TrimSpace(b.String())
}

// tsSymbol prints the digest of a TypeScript symbol pointer and returns why it
// could not, or "".
func (p *contextPack) tsSymbol(ptr pointer, data []byte) string {
	line, text, ok := tsDeclHead(data, ptr.Symbol)
	if !ok {
		return "no declaration of `" + ptr.Symbol + "`"
	}
	fmt.Fprintf(p.w, "  %s (%s:%d):\n", ptr.Symbol, ptr.File, line)
	for l := range strings.SplitSeq(text, "\n") {
		fmt.Fprintf(p.w, "    %s\n", l)
	}
	if !p.rgOK {
		fmt.Fprintln(p.w, "  usages: not read (rg is not on PATH)")
		return ""
	}
	name := lastSegment(ptr.Symbol)
	var uses []string
	decl := fmt.Sprintf("%s:%d", ptr.File, line)
	for _, l := range p.finder.rgLines(name) {
		if isTS(strings.SplitN(l, ":", 2)[0]) && l != decl {
			uses = append(uses, l)
		}
	}
	fmt.Fprintf(p.w, "  usages: rg result, not verified: %s%s\n", p.finder.summarize(uses), checkWith(name, "*.ts", "*.tsx"))
	return ""
}

// tsDirDigest prints the test files and test helpers next to a TypeScript file.
func (p *contextPack) tsDirDigest(dir string) {
	entries, err := os.ReadDir(filepath.Join(p.root, dir))
	if err != nil {
		return
	}
	var files, helpers []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !testFileRe.MatchString(name) || !isTS(name) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(p.root, dir, name))
		if err != nil {
			continue
		}
		files = append(files, fmt.Sprintf("%s (%d lines)", name, bytes.Count(data, []byte("\n"))))
		helpers = append(helpers, tsHelpers(dir, name, data)...)
	}
	if len(files) == 0 {
		fmt.Fprintf(p.w, "directory %s: no test files\n", dir)
		return
	}
	fmt.Fprintf(p.w, "directory %s: test files: %s\n", dir, strings.Join(files, ", "))
	for _, h := range helpers[:min(len(helpers), maxHelpers)] {
		fmt.Fprintf(p.w, "  helper %s\n", h)
	}
	if len(helpers) > maxHelpers {
		fmt.Fprintf(p.w, "  ... and %d more helpers\n", len(helpers)-maxHelpers)
	}
}

// tsHelpers is one line per top-level function or arrow-function const of a
// test file: `signature (file:line)`.
func tsHelpers(dir, name string, data []byte) []string {
	lines := strings.Split(string(data), "\n")
	var out []string
	for i, l := range lines {
		if tsHelperRe.MatchString(l) {
			out = append(out, fmt.Sprintf("%s (%s:%d)", tsSignature(lines, i), filepath.Join(dir, name), i+1))
		}
	}
	return out
}

// tsContinues reports whether the statement at lines[j] goes on: the line ends
// in an operator, or the next one starts with one.
func tsContinues(lines []string, j int) bool {
	t := strings.TrimSpace(lines[j])
	if t == "" || strings.ContainsAny(t[len(t)-1:], "=|&,(<:") {
		return true
	}
	if j+1 < len(lines) {
		next := strings.TrimSpace(lines[j+1])
		return next != "" && strings.ContainsAny(next[:1], "|&.?")
	}
	return false
}
