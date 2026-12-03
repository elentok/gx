package ticketspec

import "testing"

func TestFindGoDecl(t *testing.T) {
	t.Parallel()
	const src = `package p

const (
	Alpha = iota
	Beta
)

var (
	one, Two = 1, 2
)

type (
	Set[K comparable] struct{ Field K }
	Doer              interface{ Do() }
)

func Free() {
	local := 1
	const Inner = 2
	_, _ = local, Inner
}

func (s *Set[K]) Add() {}

//line other.go:900
func After() {}
`
	const broken = `package p

var (
	Early = 1
)

func Late( {
`
	cases := []struct {
		src, name string
		line, col int // zero: not found
	}{
		{src, "Beta", 5, 2},
		{src, "Two", 9, 7},
		{src, "Doer", 14, 2},
		{src, "Free", 17, 6},
		{src, "Add", 23, 18},
		{src, "Set.Add", 23, 18},
		{src, "After", 26, 6},
		{src, "local", 0, 0},
		{src, "Inner", 0, 0},
		{src, "Field", 0, 0},
		{src, "Do", 0, 0},
		{src, "Doer.Do", 0, 0},
		{src, "Other.Add", 0, 0},
		{src, "Set.Free", 0, 0},
		{broken, "Early", 4, 2},
		{broken, "Missing", 0, 0},
		{"not go at all", "Early", 0, 0},
		{"", "Early", 0, 0},
	}
	for _, c := range cases {
		line, col, ok := FindGoDecl([]byte(c.src), c.name)
		if line != c.line || col != c.col || ok != (c.line != 0) {
			t.Errorf("FindGoDecl(%q) = %d, %d, %v, want %d, %d", c.name, line, col, ok, c.line, c.col)
		}
	}
}
