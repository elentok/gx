package migrations

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets"
)

func cwdRegistry() *Registry {
	r := spendRegistry()
	r.Register(Step{Name: codexCwdStepName, Append: true, Run: fixCodexCwd})
	return r
}

func storeRecords(t *testing.T, state string) map[string]spendstore.Record {
	t.Helper()
	st, err := spendstore.Open(filepath.Join(state, spendstore.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	out := map[string]spendstore.Record{}
	for _, id := range []string{"cx1#1", "cx1#2", "sub#1", "cx2#1", "cx3#1", "cx4#1", "claude#1", "imp#1"} {
		r, ok, err := st.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if ok {
			out[id] = r
		}
	}
	return out
}

func TestCodexCwdMigration(t *testing.T) {
	env, state := ledgerFixture(t)
	checkout := t.TempDir()
	body := fmt.Sprintf(`{"repo":%q}`, checkout)
	if err := os.WriteFile(filepath.Join(env.Root, config.ProjectFileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	project := tickets.ProjectName(env.Root)
	codexSessionRecord(t, env, "cx1")
	if err := os.WriteFile(filepath.Join(env.Root, "queued/issues/01-a.md"),
		[]byte("---\nid: \"01\"\nstatus: done\ntype: implement\nsession_ids: [q1, cx1]\n---\nBody.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gone := filepath.Join(t.TempDir(), "gone")
	inside := filepath.Join(checkout, "wt-gone")

	st, err := spendstore.Open(filepath.Join(state, spendstore.FileName))
	if err != nil {
		if mkErr := os.MkdirAll(state, 0o755); mkErr != nil {
			t.Fatal(mkErr)
		}
		st, err = spendstore.Open(filepath.Join(state, spendstore.FileName))
		if err != nil {
			t.Fatal(err)
		}
	}
	day := "2026-01-01"
	old := func(id, harness, root, proj string) {
		if err := st.Upsert(spendstore.Record{ID: id, Harness: harness, Day: day, Root: root, Project: proj, Group: "Other"}); err != nil {
			t.Fatal(err)
		}
	}
	old("cx1#1", spendstore.HarnessCodex, "cx1", "/deleted/worktree")
	old("cx1#2", spendstore.HarnessCodex, "cx1", "/deleted/worktree")
	old("sub#1", spendstore.HarnessCodex, "cx1", "/deleted/worktree")
	old("cx2#1", spendstore.HarnessCodex, "cx2", inside)
	old("cx3#1", spendstore.HarnessCodex, "cx3", gone)
	if err := st.Upsert(spendstore.Record{ID: "cx4#1", Harness: spendstore.HarnessCodex, Day: day, Root: "cx4", Project: "kept", Cwd: "/kept", Group: "Other"}); err != nil {
		t.Fatal(err)
	}
	old("claude#1", spendstore.HarnessClaude, "claude", "p")
	old("imp#1", spendstore.HarnessClaude, "imp", "")
	st.Close()

	before := storeRecords(t, state)
	afterCodexCwd = func() error { return errors.New("crash midway") }
	t.Cleanup(func() { afterCodexCwd = nil })
	if _, _, err := cwdRegistry().Run(env); err == nil {
		t.Fatal("step succeeded, want the seam error")
	}
	if _, err := os.Stat(filepath.Join(state, codexCwdDoneFile)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("marker after a failed step: err = %v, want not exist", err)
	}

	afterCodexCwd = nil
	if _, _, err := cwdRegistry().Run(env); err != nil {
		t.Fatal(err)
	}
	after := storeRecords(t, state)
	want := map[string][2]string{ // id -> cwd, project
		"cx1#1": {"/deleted/worktree", project},
		"cx1#2": {"/deleted/worktree", project},
		"sub#1": {"/deleted/worktree", project},
		"cx2#1": {inside, project},
		"cx3#1": {gone, ""},
		"cx4#1": {"/kept", "kept"},
	}
	for id, w := range want {
		if got := [2]string{after[id].Cwd, after[id].Project}; got != w {
			t.Errorf("%s cwd/project = %v, want %v", id, got, w)
		}
	}
	for _, id := range []string{"claude#1", "imp#1"} {
		if !reflect.DeepEqual(before[id], after[id]) {
			t.Errorf("%s changed: %+v -> %+v", id, before[id], after[id])
		}
	}

	// A second start changes nothing and does not open the store's work again.
	if err := os.Remove(filepath.Join(state, codexCwdDoneFile)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := cwdRegistry().Run(env); err != nil {
		t.Fatal(err)
	}
	if again := storeRecords(t, state); !reflect.DeepEqual(after, again) {
		t.Errorf("rows changed on a repeat run:\n%+v\n%+v", after, again)
	}
}
