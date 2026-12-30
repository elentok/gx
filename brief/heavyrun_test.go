package brief

import (
	"path/filepath"
	"testing"

	"github.com/elentok/gx/testutil"
)

func TestHeavyRun(t *testing.T) {
	t.Parallel()
	module := func(path string) string {
		root := t.TempDir()
		testutil.Mkdir(t, filepath.Join(root, ".git"))
		testutil.WriteFile(t, root, "go.mod", "module "+path+"\n")
		return root
	}
	gx, other := module("github.com/elentok/gx"), module("example.com/other")

	for _, tc := range []struct {
		name  string
		root  string
		under string // where the run starts, from the root
		args  []string
		want  bool
	}{
		{"all packages", gx, "", []string{"./..."}, true},
		{"pattern of a folder", gx, "", []string{"./check/..."}, true},
		{"one other package", gx, "", []string{"./check"}, false},
		{"server", gx, "", []string{"./server"}, true},
		{"under server", gx, "", []string{"./server/sched"}, true},
		{"a name that only starts like server", gx, "", []string{"./serverx"}, false},
		{"gxfixture", gx, "", []string{"./testutil/gxfixture"}, true},
		{"under gxfixture", gx, "", []string{"./testutil/gxfixture/sub"}, true},
		{"testutil itself", gx, "", []string{"./testutil"}, false},
		{"second of two packages", gx, "", []string{"./check", "./server"}, true},
		{"a flag value is no package", gx, "", []string{"-tags", "./server", "./check"}, false},
		{"after -args", gx, "", []string{"./check", "-args", "./..."}, false},
		{"import path", gx, "", []string{"github.com/elentok/gx/server/sched"}, true},
		{"import path of a light package", gx, "", []string{"github.com/elentok/gx/check"}, false},
		{"relative path below the root", gx, "check", []string{"../server"}, true},
		{"dot inside server", gx, "server", []string{"."}, true},
		{"no package at the root", gx, "", []string{"-count=1"}, false},
		{"no package inside server", gx, "server", nil, true},
		{"another repo, pattern", other, "", []string{"./..."}, true},
		{"another repo, its server", other, "", []string{"./server"}, true},
		{"another repo, another folder", other, "", []string{"./api"}, false},
		{"-run", gx, "", []string{"-run", "TestX", "./..."}, false},
		{"-run=", gx, "", []string{"-run=TestX", "./..."}, false},
		{"--run", gx, "", []string{"--run", "TestX", "./server"}, false},
		{"--run=", gx, "", []string{"./server", "--run=TestX"}, false},
		{"-test.run", gx, "", []string{"-test.run", "TestX", "./..."}, false},
		{"-test.run=", gx, "", []string{"-test.run=TestX", "./..."}, false},
		{"-run for the test binary only", gx, "", []string{"./...", "-args", "-run=x"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := heavyRun(GoTest{}, filepath.Join(tc.root, tc.under), tc.args); got != tc.want {
				t.Errorf("heavyRun(%q under %q) = %v, want %v", tc.args, tc.under, got, tc.want)
			}
		})
	}
	if heavyRun(GoVet{}, gx, []string{"./..."}) {
		t.Error("go-vet is heavy")
	}
}
