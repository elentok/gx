package harness_test

import (
	"slices"
	"testing"

	"github.com/elentok/gx/harness"
)

func TestAddDirValues(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct{ args, want []string }{
		"separate value":  {[]string{"--add-dir", "/x/My Docs"}, []string{"/x/My Docs"}},
		"equals value":    {[]string{"--add-dir=/x/a"}, []string{"/x/a"}},
		"repeated flag":   {[]string{"--add-dir", "/a", "--add-dir=/b", "--add-dir", "/c"}, []string{"/a", "/b", "/c"}},
		"several values":  {[]string{"--add-dir", "/a", "b", "--verbose", "c"}, []string{"/a", "b"}},
		"equals then arg": {[]string{"--add-dir=/a", "b"}, []string{"/a"}},
		"no value":        {[]string{"--add-dir", "--verbose"}, nil},
		"empty value":     {[]string{"--add-dir="}, nil},
		"no flag":         {[]string{"--verbose", "--model", "x"}, nil},
	} {
		if got := harness.AddDirValues(harness.Claude, tc.args); !slices.Equal(got, tc.want) {
			t.Errorf("%s: AddDirValues(%q) = %q, want %q", name, tc.args, got, tc.want)
		}
	}
	if got := harness.AddDirValues(harness.Codex, []string{"--add-dir", "/a"}); got != nil {
		t.Errorf("codex: AddDirValues = %q, want none", got)
	}
}
