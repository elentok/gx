package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/config/registry"
	"github.com/elentok/gx/server/settingsapi"
)

func TestPRFlowRetiredKeyScenario_KeyIsListedAndRemovable(t *testing.T) {
	t.Parallel()
	sc, ok := Scenarios["pr-flow-retired-key"]
	if !ok {
		t.Fatal(`scenario "pr-flow-retired-key" is not registered`)
	}

	dir := t.TempDir()
	projectFile := filepath.Join(dir, config.ProjectFileName)
	// The seed wraps ProjectExtra in an object the same way.
	if err := os.WriteFile(projectFile, []byte(`{"name":"demo"`+sc.ProjectExtra[project]+`}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// The registry entry wins over the retired list, so read with the entry gone.
	retired := registry.Key("skills", "pr-text")
	w := &settingsapi.Writer{
		Registry: registry.New(slices.DeleteFunc(registry.Default().All(), func(e registry.Entry) bool {
			return e.Key.Equal(retired)
		})...),
		GlobalPath: filepath.Join(dir, "config.json"),
		ProjectDir: func(string) (string, error) { return dir, nil },
	}
	target := settingsapi.Target{Project: project}

	resp, err := w.Read(target, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(resp.Project.RetiredKeys, []string{"skills.pr-text"}) {
		t.Fatalf("retired keys = %v, want skills.pr-text", resp.Project.RetiredKeys)
	}

	want := readJSON(t, projectFile)
	delete(want["skills"].(map[string]any), "pr-text")
	if _, err := w.Write(target, []settingsapi.Change{{Key: retired, Remove: true}}); err != nil {
		t.Fatal(err)
	}
	if got := readJSON(t, projectFile); !reflect.DeepEqual(got, want) {
		t.Errorf("project file = %v, want %v", got, want)
	}
}

func readJSON(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}
