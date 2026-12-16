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
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/elentok/gx/cmd/ticketsdraft/tsnames"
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
			lines = tsnames.Names(string(src))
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
