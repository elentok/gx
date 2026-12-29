package fixturetest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
)

// TestNames lists the tests in the current directory (the package directory
// under go test) whose name starts with one of the prefixes, sorted. A shared
// fixture's RunMatches takes them, so a new test needs no hand-kept list.
func TestNames(prefixes ...string) ([]string, error) {
	files, err := filepath.Glob("*_test.go")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, file := range files {
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		for _, decl := range parsed.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && isTest(fn) && slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(fn.Name.Name, p) }) {
				names = append(names, fn.Name.Name)
			}
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// isTest reports whether fn is a top-level func TestXxx(t *testing.T).
// TestMain takes *testing.M, so it is not one.
func isTest(fn *ast.FuncDecl) bool {
	params := fn.Type.Params.List
	if fn.Recv != nil || !strings.HasPrefix(fn.Name.Name, "Test") || len(params) != 1 || len(params[0].Names) > 1 {
		return false
	}
	star, ok := params[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "T"
}
