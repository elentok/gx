package projects

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/settings"
)

func TestGoCacheRoots(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	build, modules := filepath.Join(home, "go-build"), filepath.Join(home, "modules")
	env := []string{"HOME=" + home, "GOCACHE=" + home, "GOMODCACHE=" + modules, "GOCACHE=" + build}
	want := []string{build, modules}
	for i, dir := range want {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil {
			t.Fatal(err)
		}
		want[i] = resolved
	}
	if got := goCacheRoots(config.DirsFrom(env)); !slices.Equal(got, want) {
		t.Fatalf("roots = %v, want %v", got, want)
	}
	if got := goCacheRoots(config.DirsFrom(append(env, "GOCACHE="+home, "GOMODCACHE=relative"))); len(got) != 0 {
		t.Fatalf("unexpected roots = %v", got)
	}
}

func TestGoCacheRootsUsesGoDefaults(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	bin := filepath.Join(home, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\nexec /bin/cat \"$GX_GO_TEST_ENV_FILE\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	build, modules := filepath.Join(home, "build"), filepath.Join(home, "mod")
	values, err := json.Marshal(map[string]string{"GOCACHE": build, "GOMODCACHE": modules})
	if err != nil {
		t.Fatal(err)
	}
	valuesFile := filepath.Join(home, "go-env.json")
	if err := os.WriteFile(valuesFile, values, 0o600); err != nil {
		t.Fatal(err)
	}
	env := []string{"HOME=" + home, "PATH=" + bin, "GX_GO_TEST_ENV_FILE=" + valuesFile}
	got := goCacheRoots(config.DirsFrom(env))
	resolvedHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(resolvedHome, "build"), filepath.Join(resolvedHome, "mod")}
	if !slices.Equal(got, want) {
		t.Fatalf("roots = %v, want %v", got, want)
	}
}

func TestCodexRootsPrepareCheckLockFiles(t *testing.T) {
	t.Parallel()
	home, state, store := t.TempDir(), t.TempDir(), t.TempDir()
	set := &settings.Holder{}
	set.Store(&settings.Settings{})
	registry := NewRegistry(func() Env {
		return Env{TicketStore: store, Env: []string{"HOME=" + home}}
	}, nil, nil, set, nil, nil, nil)
	roots := registry.CodexRoots("proj", "XDG_STATE_HOME="+state)
	gxState := filepath.Join(state, "gx")
	for _, name := range []string{"check-full.lock", "check-full.intent.lock", "check-waiting/slot-0", "check-waiting/slot-1"} {
		if _, err := os.Stat(filepath.Join(gxState, name)); err != nil {
			t.Errorf("%s was not prepared: %v", name, err)
		}
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(gxState, "check-waiting"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(roots, filepath.Join(gxState, "check-waiting")) && !slices.Contains(roots, resolved) {
		t.Errorf("roots %v missing the check-waiting dir", roots)
	}
	if slices.Contains(roots, gxState) {
		t.Errorf("roots %v grant the whole state dir", roots)
	}
}

func TestCodexRootsPrepareGoCacheLockForLaunchEnvironment(t *testing.T) {
	t.Parallel()
	home, state, store := t.TempDir(), t.TempDir(), t.TempDir()
	set := &settings.Holder{}
	set.Store(&settings.Settings{})
	registry := NewRegistry(func() Env {
		return Env{TicketStore: store, Env: []string{"HOME=" + home}}
	}, nil, nil, set, nil, nil, nil)
	cache := filepath.Join(home, "build")
	roots := registry.CodexRoots("proj", "XDG_STATE_HOME="+state, "GOCACHE="+cache)
	resolvedCache, err := filepath.EvalSymlinks(cache)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(roots, resolvedCache) {
		t.Errorf("roots %v missing Go cache %s", roots, resolvedCache)
	}
	if _, err := os.Stat(filepath.Join(state, "gx", "gx-gocache.lock")); err != nil {
		t.Errorf("Go cache lock was not prepared: %v", err)
	}
}
