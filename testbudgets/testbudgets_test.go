package testbudgets

import "testing"

func TestFor(t *testing.T) {
	b := Budgets{Default: 10, Packages: map[string]float64{"a/b": 20}}
	if got := b.For("a/b"); got != 20 {
		t.Errorf("override: got %v, want 20", got)
	}
	if got := b.For("c/d"); got != 10 {
		t.Errorf("default: got %v, want 10", got)
	}
}

func TestParse(t *testing.T) {
	b, err := Parse([]byte(`{"default": 5, "packages": {"x": 7}}`))
	if err != nil || b.Default != 5 || b.Packages["x"] != 7 {
		t.Errorf("got %+v, %v", b, err)
	}
	if _, err := Parse([]byte(`{nope`)); err == nil {
		t.Error("want an error for malformed JSON")
	}
}
