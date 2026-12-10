package ticketsdraft

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Python symbols are found by a regex scanner like TypeScript's, and usages
// come from pyrefly's language server, else from rg.

func isPy(file string) bool { return strings.HasSuffix(file, ".py") || strings.HasSuffix(file, ".pyi") }

var (
	pyTestFileRe = regexp.MustCompile(`^(test_.*\.py|.*_test\.py|conftest\.py)$`)
	pyHelperRe   = regexp.MustCompile(`^(?:async\s+)?def\s+(\w+)`)
	pyBlockRe    = regexp.MustCompile(`^\s*(?:(?:async\s+)?def|class)\s`)
)

var pyLang = lspLang{
	tool: "pyrefly-lsp", server: "pyrefly language server", name: "Python",
	// lazy-blocking indexes the project before it answers: the default
	// indexes in the background and answers with the open file's uses only.
	args:   []string{"lsp", "--indexing-mode", "lazy-blocking"},
	globs:  []string{"*.py", "*.pyi"},
	isFile: isPy,
	find: func(root, file string) (string, string, string) {
		bin := findPyrefly(root, file)
		if bin == "" {
			return "", "", "no pyrefly in .venv/bin, venv/bin or on PATH"
		}
		// With no config pyrefly indexes nothing and answers with the open
		// file's uses only, which would read as verified.
		dir := pyProjectDir(root, file)
		if dir == "" {
			return "", "", "no pyproject.toml or pyrefly.toml from the file up to the checkout root"
		}
		return bin, dir, ""
	},
	languageID: func(string) string { return "python" },
}

// findPyrefly is the pyrefly binary for file: a .venv or venv of the file's
// directory or one above it, up to root, else the one on PATH, or "".
func findPyrefly(root, file string) string {
	exe, bin := "pyrefly", "bin"
	if runtime.GOOS == "windows" {
		exe, bin = "pyrefly.exe", "Scripts"
	}
	for dir := range upFrom(root, file) {
		for _, venv := range []string{".venv", "venv"} {
			p := filepath.Join(dir, venv, bin, exe)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	p, _ := exec.LookPath("pyrefly")
	return p
}

// pyProjectDir is the nearest directory from file up to root that holds a
// pyrefly.toml or a pyproject.toml, or "".
func pyProjectDir(root, file string) string {
	for dir := range upFrom(root, file) {
		for _, name := range []string{"pyrefly.toml", "pyproject.toml"} {
			if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
				return dir
			}
		}
	}
	return ""
}

// upFrom yields the directory of file (relative to root) and each one above
// it, up to root.
func upFrom(root, file string) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		dir := filepath.Dir(filepath.Join(root, file))
		for {
			if !yield(dir) {
				return
			}
			parent := filepath.Dir(dir)
			if dir == root || parent == dir {
				return
			}
			dir = parent
		}
	}
}

// pyDeclRe matches a top-level def, async def, class or assignment of name.
func pyDeclRe(indent, name string) *regexp.Regexp {
	n := regexp.QuoteMeta(name)
	return regexp.MustCompile(`^` + indent + `(?:(?:async\s+)?def\s+` + n + `\b|class\s+` + n + `\b|` + n + `\s*(?::|=[^=]))`)
}

// pyDeclHead is the 1-based line and the head of the declaration of name in
// src, after its decorators: a def's signature without its body, a class cut
// at maxTypeLines, an assignment's statement. "Class.member" matches a method
// or attribute in the class body.
func pyDeclHead(src []byte, name string) (line int, text string, ok bool) {
	lines := strings.Split(string(src), "\n")
	typ, member, dotted := strings.Cut(name, ".")
	if !dotted {
		i := slices.IndexFunc(lines, pyDeclRe("", name).MatchString)
		if i < 0 {
			return 0, "", false
		}
		return i + 1, pyHead(lines, i), true
	}
	start := slices.IndexFunc(lines, pyDeclRe("", typ).MatchString)
	if start < 0 || !strings.HasPrefix(lines[start], "class") {
		return 0, "", false
	}
	_, head := pyScan(lines, start, true)
	end := pyBlockEnd(lines, start)
	indent := ""
	for j := head + 1; j <= end; j++ {
		if t := strings.TrimSpace(lines[j]); t != "" && !strings.HasPrefix(t, "#") {
			indent = lines[j][:len(lines[j])-len(strings.TrimLeft(lines[j], " \t"))]
			break
		}
	}
	if indent == "" {
		return 0, "", false
	}
	re := pyDeclRe(regexp.QuoteMeta(indent), member)
	for j := head + 1; j <= end; j++ {
		if re.MatchString(lines[j]) {
			return j + 1, pyHead(lines, j), true
		}
	}
	return 0, "", false
}

// pyHead is the decorators and the head of the declaration at lines[i].
func pyHead(lines []string, i int) string {
	var decorators []string
	indent := len(lines[i]) - len(strings.TrimLeft(lines[i], " \t"))
	for j := i - 1; j >= 0 && strings.HasPrefix(strings.TrimSpace(lines[j]), "@") && len(lines[j])-len(strings.TrimLeft(lines[j], " \t")) == indent; j-- {
		decorators = append([]string{strings.TrimSpace(lines[j])}, decorators...)
	}
	var head string
	switch {
	case strings.HasPrefix(strings.TrimSpace(lines[i]), "class"):
		out := lines[i : pyBlockEnd(lines, i)+1]
		if len(out) > maxTypeLines {
			out = append(out[:maxTypeLines:maxTypeLines], "...")
		}
		head = strings.Join(out, "\n")
	case pyBlockRe.MatchString(lines[i]):
		head, _ = pyScan(lines, i, true)
		head = squashSig(head)
	default:
		head, _ = pyScan(lines, i, false)
	}
	return strings.Join(append(decorators, head), "\n")
}

// pyScan reads the statement at lines[i]. With colon set it is a def or class
// header and stops before the colon that opens its body; else it stops at the
// end of the line that closes every bracket. It returns the text and the
// index of the last line read. A header gets maxSigLines, a statement
// maxTypeLines.
func pyScan(lines []string, i int, colon bool) (string, int) {
	limit := maxTypeLines
	if colon {
		limit = maxSigLines
	}
	var b strings.Builder
	depth := 0
	var quote byte
	j := i
	for ; j < len(lines) && j < i+limit; j++ {
		l := lines[j]
	chars:
		for k := 0; k < len(l); k++ {
			c := l[k]
			switch {
			case quote != 0:
				if c == '\\' && k+1 < len(l) {
					b.WriteByte(c)
					k++
					c = l[k]
				} else if c == quote {
					quote = 0
				}
			case c == '"' || c == '\'':
				quote = c
			case c == '#':
				break chars
			case c == '(' || c == '[' || c == '{':
				depth++
			case c == ')' || c == ']' || c == '}':
				depth--
			case colon && depth <= 0 && c == ':':
				return strings.TrimSpace(b.String()), j
			}
			b.WriteByte(c)
		}
		t := strings.TrimRight(b.String(), " \t")
		if !colon && depth <= 0 && !strings.HasSuffix(t, "\\") {
			return strings.TrimSpace(t), j
		}
		b.WriteByte('\n')
	}
	text := strings.TrimSpace(b.String())
	if !colon {
		text += "\n..."
	}
	return text, j - 1
}

// pyBlockEnd is the index of the last non-blank line of the block whose
// header starts at lines[i]: the lines after the header that are indented
// deeper than it.
func pyBlockEnd(lines []string, i int) int {
	indent := len(lines[i]) - len(strings.TrimLeft(lines[i], " \t"))
	_, head := pyScan(lines, i, true)
	last := head
	for j := head + 1; j < len(lines); j++ {
		t := strings.TrimSpace(lines[j])
		if t == "" {
			continue
		}
		if len(lines[j])-len(strings.TrimLeft(lines[j], " \t")) <= indent {
			break
		}
		last = j
	}
	return last
}

// pyHelpers is one line per top-level def of a test file that is not a test:
// `signature (file:line)`.
func pyHelpers(dir, name string, data []byte) []string {
	lines := strings.Split(string(data), "\n")
	var out []string
	for i, l := range lines {
		m := pyHelperRe.FindStringSubmatch(l)
		if m == nil || strings.HasPrefix(m[1], "test") {
			continue
		}
		sig, _ := pyScan(lines, i, true)
		out = append(out, fmt.Sprintf("%s (%s:%d)", squashSig(sig), filepath.Join(dir, name), i+1))
	}
	return out
}

// pyTestNames are the test files pytest finds for d/x.py by convention:
// d/test_x.py, d/x_test.py, d/tests/test_x.py and tests/test_x.py.
func pyTestNames(file string) []string {
	dir := filepath.Dir(file)
	stem := strings.TrimSuffix(strings.TrimSuffix(filepath.Base(file), ".pyi"), ".py")
	names := []string{
		filepath.Join(dir, "test_"+stem+".py"),
		filepath.Join(dir, stem+"_test.py"),
		filepath.Join(dir, "tests", "test_"+stem+".py"),
		filepath.Join("tests", "test_"+stem+".py"),
	}
	return slices.Compact(names)
}
