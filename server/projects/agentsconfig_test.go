package projects

import (
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/settings"
)

func projectFileFixture(t *testing.T) (*Registry, func(harness string, mtime time.Time), *atomic.Int32) {
	t.Helper()
	store := t.TempDir()
	projectDir := filepath.Join(store, "proj")
	if err := os.MkdirAll(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	pjson := filepath.Join(projectDir, config.ProjectFileName)
	write := func(harness string, mtime time.Time) {
		t.Helper()
		body := `{"agents":{"default-harness":"` + harness + `"}}`
		if err := os.WriteFile(pjson, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(pjson, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	var reads atomic.Int32
	orig := readProjectFile
	readProjectFile = func(dir string) (config.ProjectFile, error) {
		reads.Add(1)
		return orig(dir)
	}
	t.Cleanup(func() { readProjectFile = orig })

	hold := &settings.Holder{}
	hold.Store(&settings.Settings{AgentsDefaultHarness: "global"})
	reg := &Registry{cfg: func() Env { return Env{TicketStore: store} }, settings: hold}
	return reg, write, &reads
}

func TestAgentsConfig_CarriesBothEnvLists(t *testing.T) {
	reg, _, _ := projectFileFixture(t)
	reg.settings.Store(&settings.Settings{AgentsEnv: []string{"A=1"}})
	pjson := filepath.Join(reg.cfg().TicketStore, "proj", config.ProjectFileName)
	if err := os.WriteFile(pjson, []byte(`{"agents":{"env":["A=2"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got := reg.AgentsConfig("proj")
	if !slices.Equal(got.Env, []string{"A=1"}) || !slices.Equal(got.ProjectEnv, []string{"A=2"}) {
		t.Fatalf("Env = %v, ProjectEnv = %v", got.Env, got.ProjectEnv)
	}
	got = reg.AgentsConfig("")
	if !slices.Equal(got.Env, []string{"A=1"}) || got.ProjectEnv != nil {
		t.Fatalf("no project: Env = %v, ProjectEnv = %v", got.Env, got.ProjectEnv)
	}
}

func TestPRTextNotes_ProjectReplacesGlobal(t *testing.T) {
	for name, tt := range map[string]struct{ doc, want string }{
		"override": {`{"prompt-notes":{"pr-text":"mine"}}`, "mine"},
		"opt out":  {`{"prompt-notes":{"pr-text":""}}`, ""},
		"absent":   {`{}`, "global"},
	} {
		reg, _, _ := projectFileFixture(t)
		reg.settings.Store(&settings.Settings{PRTextNotes: "global"})
		pjson := filepath.Join(reg.cfg().TicketStore, "proj", config.ProjectFileName)
		if err := os.WriteFile(pjson, []byte(tt.doc), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := reg.PRTextNotes("proj"); got != tt.want {
			t.Errorf("%s: notes = %q, want %q", name, got, tt.want)
		}
	}
}

func TestAgentsConfig_ParsesUnchangedProjectFileOnce(t *testing.T) {
	reg, write, reads := projectFileFixture(t)
	write("codex", time.Now())

	for range 5 {
		if got := reg.AgentsConfig("proj").DefaultHarness; got != "codex" {
			t.Fatalf("DefaultHarness = %q, want codex", got)
		}
		_ = reg.CIFixSkills("proj")
	}
	if n := reads.Load(); n != 1 {
		t.Fatalf("project.json parsed %d times, want 1", n)
	}
}

func TestAgentsConfig_ReparsesAfterProjectFileChanges(t *testing.T) {
	reg, write, reads := projectFileFixture(t)
	base := time.Now()
	write("codex", base)
	if got := reg.AgentsConfig("proj").DefaultHarness; got != "codex" {
		t.Fatalf("DefaultHarness = %q, want codex", got)
	}
	write("claude", base.Add(time.Minute))
	if got := reg.AgentsConfig("proj").DefaultHarness; got != "claude" {
		t.Fatalf("after change DefaultHarness = %q, want claude", got)
	}
	if n := reads.Load(); n != 2 {
		t.Fatalf("project.json parsed %d times, want 2", n)
	}
}

func TestAgentsConfig_MissingOrInvalidProjectFileUsesGlobal(t *testing.T) {
	reg, write, _ := projectFileFixture(t)
	if got := reg.AgentsConfig("proj").DefaultHarness; got != "global" {
		t.Fatalf("missing file: DefaultHarness = %q, want global", got)
	}
	write("codex", time.Now())
	pjson := filepath.Join(reg.cfg().TicketStore, "proj", config.ProjectFileName)
	if err := os.WriteFile(pjson, []byte(`{not json`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := reg.AgentsConfig("proj").DefaultHarness; got != "global" {
		t.Fatalf("invalid file: DefaultHarness = %q, want global", got)
	}
}
