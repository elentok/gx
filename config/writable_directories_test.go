package config

import (
	"slices"
	"testing"
)

func TestWritableDirectoriesProjectAddsToGlobal(t *testing.T) {
	global := Config{Agents: DefaultAgentsConfig()}
	project := global.WithProject(ProjectFile{Agents: &AgentsConfig{WritableDirectories: []string{"/project/cache"}}})
	if !slices.Equal(project.Agents.WritableDirectories, []string{"/project/cache"}) {
		t.Fatalf("directories = %v", project.Agents.WritableDirectories)
	}
	if len(global.Agents.WritableDirectories) != 0 {
		t.Fatal("project changed global directories")
	}
}

func TestParseWritableDirectories(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  []string
	}{
		{`{}`, nil},
		{`{"agents":{"writable-directories":[]}}`, []string{}},
		{`{"agents":{"writable-directories":["/cache"]}}`, []string{"/cache"}},
	} {
		cfg, err := Parse([]byte(tc.input))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(cfg.Agents.WritableDirectories, tc.want) {
			t.Fatalf("%s: got %v, want %v", tc.input, cfg.Agents.WritableDirectories, tc.want)
		}
	}
	pf, err := ParseProjectFile([]byte(`{"agents":{"writable-directories":["/project/cache"]}}`))
	if err != nil || pf.Agents == nil || !slices.Equal(pf.Agents.WritableDirectories, []string{"/project/cache"}) {
		t.Fatalf("project directories = %+v, %v", pf.Agents, err)
	}
}

func TestWithProject_EnvListsStayApart(t *testing.T) {
	cfg, err := Parse([]byte(`{"agents":{"env":["A=1"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	pf, err := ParseProjectFile([]byte(`{"agents":{"env":["A=2","B=3"]}}`))
	if err != nil {
		t.Fatal(err)
	}
	got := cfg.WithProject(pf).Agents
	if !slices.Equal(got.Env, []string{"A=1"}) || !slices.Equal(got.ProjectEnv, []string{"A=2", "B=3"}) {
		t.Fatalf("Env = %v, ProjectEnv = %v", got.Env, got.ProjectEnv)
	}
	if none := cfg.Agents; none.ProjectEnv != nil {
		t.Fatalf("no project: ProjectEnv = %v", none.ProjectEnv)
	}
}
