package tickets

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/testutil"
)

func TestRootIn_ResolvesFromTheStoreFolder(t *testing.T) {
	store := testutil.TempRepo(t)
	project := filepath.Join(store, "mine")
	issues := filepath.Join(project, "epic", "issues")
	other := filepath.Join(store, "other", "nested")
	for _, dir := range []string{issues, other} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(project, config.ProjectFileName), []byte(`{"name": "mine"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(store, link); err != nil {
		t.Fatal(err)
	}
	const fullForm = "<project>:<epic>/<NN>"
	const register = "gx project add"

	for _, tc := range []struct {
		name, store, dir string
		want             string // project directory; empty means refused
		wantMsg, notMsg  string
	}{
		{name: "project folder", store: store, dir: project, want: project},
		{name: "nested issues folder", store: store, dir: issues, want: project},
		{name: "symlinked store path", store: link, dir: issues, want: filepath.Join(link, "mine")},
		{name: "store root", store: store, dir: store, wantMsg: fullForm, notMsg: register},
		{name: "non-project folder", store: store, dir: other, wantMsg: fullForm, notMsg: register},
		{name: "outside repo with no project", store: store, dir: testutil.TempRepo(t), wantMsg: register, notMsg: fullForm},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := RootIn(tc.store, tc.dir)
			if tc.want != "" {
				if err != nil || got != tc.want {
					t.Fatalf("RootIn = %q, %v; want %q", got, err, tc.want)
				}
				return
			}
			if !errors.Is(err, ErrNoProject) {
				t.Fatalf("err = %v, want ErrNoProject", err)
			}
			if !strings.Contains(err.Error(), tc.wantMsg) || strings.Contains(err.Error(), tc.notMsg) {
				t.Errorf("err = %q, want it to mention %q and not %q", err, tc.wantMsg, tc.notMsg)
			}
		})
	}
}

func TestProjectDirs_UnknownLandingDoesNotBreakTheScan(t *testing.T) {
	store := t.TempDir()
	for name, body := range map[string]string{
		"a": `{"name": "a", "landing": "bogus"}`,
		"b": `{"name": "b"}`,
	} {
		dir := filepath.Join(store, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, config.ProjectFileName), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	dirs, err := ProjectDirs(store)
	if err != nil {
		t.Fatal(err)
	}
	if len(dirs) != 2 {
		t.Errorf("dirs = %v, want both projects", dirs)
	}
}

func TestProjectDirOf(t *testing.T) {
	t.Parallel()
	project := filepath.Join("store", "proj")
	if got := ProjectDirOf(filepath.Join(project, "epic", "issues", "01-a.md")); got != project {
		t.Errorf("ProjectDirOf = %q, want %q", got, project)
	}
}
