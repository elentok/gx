package builtin

import "testing"

func TestIs(t *testing.T) {
	cases := []struct {
		name    string
		vcsNone bool
		want    bool
	}{
		{"scratch", true, true},
		{"gx", true, true},
		{"gx", false, false},
		{"other", true, false},
		{"other", false, false},
	}
	for _, c := range cases {
		if got := Is(c.name, c.vcsNone); got != c.want {
			t.Errorf("Is(%q, %v) = %v, want %v", c.name, c.vcsNone, got, c.want)
		}
	}
}
