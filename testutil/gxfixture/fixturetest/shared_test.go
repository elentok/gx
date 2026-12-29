package fixturetest

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
)

func TestView_HasReadMethodsOnly(t *testing.T) {
	allowed := []string{"Root", "Repo", "TicketStatus", "WaitStatus", "Detail", "History", "Explain",
		"Snapshot", "WaitPermission", "WaitPermissionBlock", "Stats", "WaitMigrated",
		"Pages", "Sessions", "Chat", "ImageFiles", "SeededAt"}
	for _, name := range allowed {
		if _, ok := reflect.TypeFor[*View]().MethodByName(name); !ok {
			t.Errorf("*View lacks the read method %s", name)
		}
	}
	banned := []string{"Stop", "Kill", "Gx", "TryGx", "Client", "Web", "Post", "Running", "Env"}
	for _, typ := range []reflect.Type{reflect.TypeFor[View](), reflect.TypeFor[*View]()} {
		for m := range typ.Methods() {
			name := m.Name
			if !slices.Contains(allowed, name) {
				t.Errorf("%s has method %s, not in the read allowlist", typ, name)
			}
			if slices.Contains(banned, name) {
				t.Errorf("%s has banned method %s", typ, name)
			}
		}
	}
	for f := range reflect.TypeFor[View]().Fields() {
		if f.IsExported() || f.Anonymous {
			t.Errorf("field %s is exported or embedded", f.Name)
		}
	}
}

func TestSharedRegistry_StartsOncePerKeyAndStopsOnce(t *testing.T) {
	var g sharedRegistry
	var starts atomic.Int32
	start := func() (*Running, error) {
		starts.Add(1)
		// Nested, because Root is two levels above the state dir.
		return &Running{StateDir: filepath.Join(t.TempDir(), "state", "x")}, nil
	}
	var wg sync.WaitGroup
	views := make([]*View, 8)
	for i := range views {
		wg.Go(func() {
			v, err := g.get("a", start)
			if err != nil {
				t.Error(err)
			}
			views[i] = v
		})
	}
	wg.Wait()
	for _, v := range views {
		if v != views[0] {
			t.Fatal("same key returned different views")
		}
	}
	other, err := g.get("b", start)
	if err != nil {
		t.Fatal(err)
	}
	if other.Root() == views[0].Root() {
		t.Error("different keys share a fixture")
	}
	if got := starts.Load(); got != 2 {
		t.Errorf("starts = %d, want 2", got)
	}
	stops := 0
	g.stopAll(func(*Running) { stops++ })
	if stops != 2 {
		t.Errorf("stops = %d, want 2", stops)
	}
	g.stopAll(func(*Running) { stops++ })
	if stops != 2 {
		t.Errorf("second stopAll stopped again: %d", stops)
	}
}

func TestView_RootAndRepoDeriveFromTheStateDir(t *testing.T) {
	d := t.TempDir()
	v := &View{r: &Running{StateDir: filepath.Join(d, "state", "x")}}
	if got := v.Root(); got != d {
		t.Errorf("Root = %q, want %q", got, d)
	}
	if got, want := v.Repo(), filepath.Join(d, "repo"); got != want {
		t.Errorf("Repo = %q, want %q", got, want)
	}
}

func TestSharedRegistry_RemembersFailedStart(t *testing.T) {
	var g sharedRegistry
	var starts int
	start := func() (*Running, error) {
		starts++
		return nil, errors.New("boom")
	}
	for range 3 {
		if _, err := g.get("k", start); err == nil {
			t.Fatal("want the start error for every caller")
		}
	}
	if starts != 1 {
		t.Errorf("starts = %d, want 1", starts)
	}
	g.stopAll(func(*Running) { t.Error("stopped a fixture that never started") })
}
