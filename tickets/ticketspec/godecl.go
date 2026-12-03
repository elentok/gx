package ticketspec

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

// FindGoDecl returns the 1-based line and byte column of name's top-level
// declaration in the Go source data, under the same rule the claim lint uses for
// a "file.go:Func" claim. "Type.Method" matches only a method on a Type receiver:
// pointer, value or generic.
func FindGoDecl(data []byte, name string) (line, col int, ok bool) {
	fset := token.NewFileSet()
	// A syntax error still leaves the declarations the parser could read.
	file, _ := parser.ParseFile(fset, "", data, parser.SkipObjectResolution)
	if file == nil {
		return 0, 0, false
	}
	typ, method, dotted := strings.Cut(name, ".")
	if dotted {
		name = method
	}
	for _, decl := range file.Decls {
		for _, ident := range declNames(decl) {
			if ident.Name != name {
				continue
			}
			if fn, isFunc := decl.(*ast.FuncDecl); dotted && (!isFunc || receiverType(fn) != typ) {
				continue
			}
			// Unadjusted: a //line directive must not move the position.
			pos := fset.PositionFor(ident.Pos(), false)
			return pos.Line, pos.Column, true
		}
	}
	return 0, 0, false
}

// declNames are the names a top-level declaration introduces.
func declNames(decl ast.Decl) []*ast.Ident {
	switch d := decl.(type) {
	case *ast.FuncDecl:
		return []*ast.Ident{d.Name}
	case *ast.GenDecl:
		var names []*ast.Ident
		for _, spec := range d.Specs {
			switch s := spec.(type) {
			case *ast.ValueSpec:
				names = append(names, s.Names...)
			case *ast.TypeSpec:
				names = append(names, s.Name)
			}
		}
		return names
	}
	return nil
}

// receiverType is the name of fn's receiver type, or "" for a plain func.
func receiverType(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return ""
	}
	expr := ast.Unparen(fn.Recv.List[0].Type)
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = ast.Unparen(star.X)
	}
	switch e := expr.(type) {
	case *ast.IndexExpr:
		expr = e.X
	case *ast.IndexListExpr:
		expr = e.X
	}
	if ident, ok := expr.(*ast.Ident); ok {
		return ident.Name
	}
	return ""
}
