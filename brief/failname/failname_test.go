package failname_test

import (
	"testing"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/brief/failname"
)

func TestIsTest(t *testing.T) {
	t.Parallel()
	var tests = []string{
		"example.com/pkg.TestX",
		"example.com/pkg.TestX/two_errors",
		"src/a.test.ts.Table reports 2 errors",
		"src/a.test.ts.load says the file failed",
		"src/a.test.ts.shows build failed",
		"disk.e2e.ts.3. Flaky › shows 1 error",
	}
	var others = []string{
		brief.Unit{Location: "example.com/pkg", Kind: brief.KindPackageFailed}.String(),
		brief.Unit{Location: "example.com/pkg", Kind: brief.KindBuildFailed}.String(),
		brief.Unit{Location: "/w/my app/src/a.test.ts", Kind: brief.KindFileFailed}.String(),
		brief.Unit{Name: failname.Unhandled}.String(),
	}
	tsc := brief.Tsc{}.Parse([]byte("a.ts(1,1): error TS1: x\nb.ts(1,1): error TS1: x\nb.ts(2,1): error TS1: y\nerror TS2: z\n"), 1)
	for _, u := range tsc.Failures {
		others = append(others, u.String())
	}
	if len(others) != 7 {
		t.Fatalf("non-test names = %q, want 7", others)
	}
	for _, name := range tests {
		if !failname.IsTest(name) {
			t.Errorf("IsTest(%q) = false, want true", name)
		}
	}
	for _, name := range others {
		if failname.IsTest(name) {
			t.Errorf("IsTest(%q) = true, want false", name)
		}
	}
}
