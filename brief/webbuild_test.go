package brief_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/elentok/gx/brief"
)

func TestWebBuildReport(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, out, want, not string
	}{
		{"type errors grouped", "preamble\nsrc/a.ts(1,2): error TS1005: first\n", "src/a.ts", "preamble"},
		{"other failure from the first error line", "preamble\nerror: no lockfile\n", "no lockfile", "preamble"},
	} {
		var w bytes.Buffer
		brief.WebBuild{}.Report(&w, []byte(tc.out), "x.log")
		if got := w.String(); !strings.Contains(got, tc.want) || strings.Contains(got, tc.not) {
			t.Errorf("%s: Report = %q", tc.name, got)
		}
	}
}
