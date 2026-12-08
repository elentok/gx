package ticketsdraft

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// testNameFacts lists, per existing test file of the entries, the names of its
// tests and the declarations of its helpers. A file with neither adds nothing.
func testNameFacts(root string, entries []string) []string {
	var facts, seen []string
	for _, entry := range entries {
		file, _, _ := strings.Cut(entry, ":")
		file = path.Clean(file)
		if slices.Contains(seen, file) || !testFileRe.MatchString(file) {
			continue
		}
		seen = append(seen, file)
		src, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			continue
		}
		var lines []string
		if strings.HasSuffix(file, ".go") {
			lines = goTestNames(src)
		} else {
			lines = webTestNames(string(src))
		}
		if len(lines) == 0 {
			continue
		}
		// The fence is plain, so the claim lint skips the quoted source. Each
		// line starts with a label, so no title can close it.
		facts = append(facts, fmt.Sprintf("tests and helpers of `%s`:\n  ```\n  %s\n  ```", file, strings.Join(lines, "\n  ")))
	}
	return facts
}

func goTestNames(src []byte) []string {
	fset := token.NewFileSet()
	// A file that does not parse still yields the declarations before the error.
	f, _ := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if f == nil {
		return nil
	}
	srcLines := strings.Split(string(src), "\n")
	var out []string
	for _, decl := range f.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && isGoTestName(d.Name.Name) {
				out = append(out, "test "+d.Name.Name)
				continue
			}
			// An empty file set drops the line breaks of the source.
			var b bytes.Buffer
			if err := printer.Fprint(&b, token.NewFileSet(), &ast.FuncDecl{Recv: d.Recv, Name: d.Name, Type: d.Type}); err == nil {
				out = append(out, "helper "+oneLine(b.String()))
			}
		case *ast.GenDecl:
			if d.Tok != token.TYPE {
				continue
			}
			for _, spec := range d.Specs {
				line := declLine(srcLines[fset.Position(spec.Pos()).Line-1])
				if !strings.HasPrefix(line, "type ") {
					line = "type " + line
				}
				out = append(out, "helper "+line)
			}
		}
	}
	return out
}

// isGoTestName follows the naming rule of `go test`. TestMain is a helper.
func isGoTestName(name string) bool {
	if name == "TestMain" {
		return false
	}
	for _, prefix := range []string{"Test", "Fuzz", "Benchmark", "Example"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			r, _ := utf8.DecodeRuneInString(rest)
			return rest == "" || !unicode.IsLower(r)
		}
	}
	return false
}

func declLine(line string) string {
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), "{"))
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

var (
	webCallRe = regexp.MustCompile(`\b(?:test|it|describe)((?:\s*\.\s*\w+)*)\s*(?:<[^()]*>\s*)?[(` + "`" + `]`)
	webDeclRe = regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?(?:default[ \t]+)?(?:(?:async[ \t]+)?function\b|(?:abstract[ \t]+)?class[ \t]+\w|const[ \t]+(\w+))`)
	// arrowStartRe matches a value that is a function without a parameter list
	// in parentheses.
	arrowStartRe = regexp.MustCompile(`^(?:async\s+)?(?:function\b|\w+\s*=>)`)
	asyncRe      = regexp.MustCompile(`^(?:async\b\s*)?(?:<[^()]*>\s*)?`)
)

// webModifiers are the members a test call may go through. The value is true
// when the member takes its own argument before the call that holds the title.
var webModifiers = map[string]bool{
	"each": true, "for": true, "skipIf": true, "runIf": true,
	"only": false, "skip": false, "todo": false, "fails": false, "fail": false, "fixme": false,
	"slow": false, "concurrent": false, "sequential": false, "shuffle": false,
	"describe": false, "serial": false, "parallel": false,
}

type webName struct {
	at   int
	line string
}

// webTestNames reads a TypeScript test file without a parser: it searches a
// copy with the comments and literals blanked, and reads the text from src.
func webTestNames(src string) []string {
	code := maskLiterals(src)
	var found []webName
	for _, m := range webCallRe.FindAllStringSubmatchIndex(code, -1) {
		if title, ok := webTitle(src, code, m); ok {
			found = append(found, webName{m[0], "test " + title})
		}
	}
	depth, done := 0, 0
	for _, m := range webDeclRe.FindAllStringSubmatchIndex(code, -1) {
		for ; done < m[0]; done++ {
			depth += bracketStep(code[done])
		}
		if depth != 0 || m[2] >= 0 && !isFunctionValue(code[m[3]:]) {
			continue
		}
		line, _, _ := strings.Cut(src[m[0]:], "\n")
		found = append(found, webName{m[0], "helper " + declLine(line)})
	}
	slices.SortFunc(found, func(a, b webName) int { return a.at - b.at })
	var out []string
	for _, n := range found {
		out = append(out, n.line)
	}
	return out
}

// webTitle is the title of the call that webCallRe matched at m.
func webTitle(src, code string, m []int) (string, bool) {
	if m[0] > 0 && strings.ContainsRune(".$", rune(code[m[0]-1])) {
		return "", false // a method of another object, such as a regexp's test
	}
	curried := false
	for _, member := range strings.Split(code[m[2]:m[3]], ".")[1:] {
		takesArg, ok := webModifiers[strings.TrimSpace(member)]
		if !ok {
			return "", false
		}
		curried = curried || takesArg
	}
	open := m[1] - 1
	if curried {
		var end int
		if code[open] == '`' {
			end = open + 1 + strings.IndexByte(code[open+1:], '`')
		} else {
			end = closingBracket(code, open)
		}
		if end <= open {
			return "", false
		}
		open = skipSpace(code, end+1)
	}
	if open >= len(code) || code[open] != '(' {
		return "", false
	}
	quote := skipSpace(code, open+1)
	if quote >= len(code) || !strings.ContainsRune("\"'`", rune(code[quote])) {
		return "", false
	}
	end := strings.IndexByte(code[quote+1:], code[quote])
	if end < 0 {
		return "", false
	}
	return oneLine(src[quote+1 : quote+1+end]), true
}

// isFunctionValue reports whether the declaration that continues with rest
// assigns a function.
func isFunctionValue(rest string) bool {
	depth := 0
	for i := 0; i < len(rest); i++ {
		depth += bracketStep(rest[i])
		if depth != 0 || rest[i] != '=' {
			if depth <= 0 && rest[i] == ';' {
				return false
			}
			continue
		}
		if i+1 < len(rest) && rest[i+1] == '>' {
			continue // the arrow of a function type
		}
		value := strings.TrimSpace(rest[i+1:])
		if arrowStartRe.MatchString(value) {
			return true
		}
		value = asyncRe.ReplaceAllString(value, "")
		if !strings.HasPrefix(value, "(") {
			return false
		}
		end := closingBracket(value, 0)
		if end < 0 {
			return false
		}
		after := strings.TrimSpace(value[end+1:])
		return strings.HasPrefix(after, "=>") || strings.HasPrefix(after, ":")
	}
	return false
}

func bracketStep(c byte) int {
	switch c {
	case '(', '[', '{':
		return 1
	case ')', ']', '}':
		return -1
	}
	return 0
}

// closingBracket is the index of the bracket that closes the one at open, or -1.
func closingBracket(code string, open int) int {
	depth := 0
	for i := open; i < len(code); i++ {
		if depth += bracketStep(code[i]); depth == 0 {
			return i
		}
	}
	return -1
}

func skipSpace(s string, i int) int {
	for i < len(s) && unicode.IsSpace(rune(s[i])) {
		i++
	}
	return i
}

// maskLiterals blanks the comments of src and the inside of its string,
// template and regexp literals. Offsets and line breaks stay.
func maskLiterals(src string) string {
	out := []byte(src)
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			if out[i] != '\n' {
				out[i] = '_'
			}
		}
	}
	var prev byte // the last code byte that is not a space
	for i := 0; i < len(src); i++ {
		c := src[i]
		switch end := commentEnd(src, i); {
		case end > 0:
			for j := i; j < end; j++ {
				if out[j] != '\n' {
					out[j] = ' '
				}
			}
			i = end - 1
			continue
		case c == '"' || c == '\'' || c == '`',
			c == '/' && startsRegexp(src, i, prev):
			// An unclosed quote or slash is JSX text, not a literal.
			if end := literalEnd(src, i); end > 0 {
				blank(i+1, end)
				i = end
			}
		}
		if !unicode.IsSpace(rune(c)) {
			prev = c
		}
	}
	return string(out)
}

// commentEnd is the index after the comment that opens at i, or 0 when none
// does.
func commentEnd(src string, i int) int {
	switch {
	case strings.HasPrefix(src[i:], "//"):
		if n := strings.IndexByte(src[i:], '\n'); n >= 0 {
			return i + n
		}
	case strings.HasPrefix(src[i:], "/*"):
		if n := strings.Index(src[i+2:], "*/"); n >= 0 {
			return i + 2 + n + 2
		}
	default:
		return 0
	}
	return len(src)
}

func startsRegexp(src string, i int, prev byte) bool {
	if i+1 < len(src) && src[i+1] == '>' {
		return false // the end of a JSX tag
	}
	return prev == 0 || strings.IndexByte("(,=:[!&|?{};+-*%^~>", prev) >= 0 ||
		strings.HasSuffix(strings.TrimRight(src[:i], " "), "return")
}

// literalEnd is the index of the delimiter that closes the literal opening at
// start, or -1. Only a template literal spans lines.
func literalEnd(src string, start int) int {
	quote := src[start]
	inClass := false
	for i := start + 1; i < len(src); i++ {
		switch c := src[i]; {
		case c == '\\':
			i++
		case c == '\n' && quote != '`':
			return -1
		case quote == '`' && strings.HasPrefix(src[i:], "${"):
			if i = substitutionEnd(src, i+1); i < 0 {
				return -1
			}
		case quote == '/' && (c == '[' || c == ']'):
			inClass = c == '['
		case c == quote && !inClass:
			return i
		}
	}
	return -1
}

// substitutionEnd is the index of the brace that closes the template
// substitution opening at open, or -1.
func substitutionEnd(src string, open int) int {
	depth := 0
	for i := open; i < len(src); i++ {
		if end := commentEnd(src, i); end > 0 {
			i = end - 1
			continue
		}
		switch src[i] {
		case '"', '\'', '`':
			if i = literalEnd(src, i); i < 0 {
				return -1
			}
		case '{':
			depth++
		case '}':
			if depth--; depth == 0 {
				return i
			}
		}
	}
	return -1
}
