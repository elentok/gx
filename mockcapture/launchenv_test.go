package mockcapture

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/brief/pathenv"
	"github.com/elentok/gx/config"
)

func TestLaunchEnv(t *testing.T) {
	store := t.TempDir()
	project := filepath.Join(store, "proj")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	projectFile := `{"agents":{"env":["PATH=/project"]}}`
	if err := os.WriteFile(filepath.Join(project, config.ProjectFileName), []byte(projectFile), 0o644); err != nil {
		t.Fatal(err)
	}
	var cfg config.Config
	cfg.TicketStore.Path = store
	cfg.Agents.Env = []string{"PATH=/global", "GLOBAL=1"}

	for _, tc := range []struct{ name, dir, want string }{
		{name: "the project row wins", dir: project, want: "PATH=/project"},
		{name: "outside a project", dir: t.TempDir(), want: "PATH=/global"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := LaunchEnv([]string{"PATH=/base"}, cfg, tc.dir)
			if got, _ := pathenv.PathRow(env); got != tc.want {
				t.Errorf("PATH row = %q in %q, want %q", got, env, tc.want)
			}
		})
	}
}
