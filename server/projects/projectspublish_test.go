package projects

import (
	"slices"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

type noBusy struct{}

func (noBusy) BusyAddresses() []string { return nil }

// publishRig is a Registry on an empty store whose publish func records what
// the project list showed at the moment of each call.
type publishRig struct {
	reg    *Registry
	events []string
	listed [][]string // project names visible to Dir at each publish
}

func newPublishRig(t *testing.T) *publishRig {
	t.Helper()
	store := t.TempDir()
	r := &publishRig{}
	r.reg = NewRegistry(func() Env { return Env{TicketStore: store} }, nil, nil, nil, nil, noBusy{}, func(event string) {
		r.events = append(r.events, event)
		var seen []string
		for _, name := range []string{"one", "two"} {
			if _, err := r.reg.Dir(name); err == nil {
				seen = append(seen, name)
			}
		}
		r.listed = append(r.listed, seen)
	})
	return r
}

func (r *publishRig) add(t *testing.T, name, path string) ops.AddProjectResult {
	t.Helper()
	res, err := r.reg.Add(ops.AddProjectRequest{Path: path, Name: name, VCS: config.VCSNone})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestSaveChecksPublish_NothingOnARefusal(t *testing.T) {
	t.Parallel()
	r := newPublishRig(t)
	r.add(t, "one", t.TempDir())
	r.events = nil
	checks := NewChecks(nil, r.reg, nil)
	cfg := []byte(`{"lint":false}`)

	for name, req := range map[string]wire.SaveChecksRequest{
		"unknown project":  {Project: "none", Target: wire.SaveTargetRepo, Checks: cfg},
		"empty checks":     {Project: "one", Target: wire.SaveTargetProjectJSON},
		"repo with no VCS": {Project: "one", Target: wire.SaveTargetRepo, Checks: cfg},
	} {
		if res, err := checks.Save(req); err != nil || !res.Refused {
			t.Errorf("%s: save = %+v, %v; want a refusal", name, res, err)
		}
	}

	if len(r.events) != 0 {
		t.Errorf("events = %v, want none", r.events)
	}
}

func TestRegistryPublish_OncePerRealChangeAfterTheProjectShows(t *testing.T) {
	t.Parallel()
	r := newPublishRig(t)
	path := t.TempDir()

	if res := r.add(t, "one", path); res.Refused {
		t.Fatalf("add = %+v", res)
	}
	if want := []string{wire.EventProjectsChanged}; !slices.Equal(r.events, want) {
		t.Fatalf("events after add = %v, want %v", r.events, want)
	}
	if !slices.Equal(r.listed[0], []string{"one"}) {
		t.Errorf("project list at the add publish = %v, want [one]", r.listed[0])
	}

	if res, err := r.reg.SetPath(wire.ProjectRequest{Name: "one", Path: t.TempDir()}); err != nil || res.Refused {
		t.Fatalf("set path = %+v, %v", res, err)
	}
	if len(r.events) != 2 {
		t.Fatalf("events after set path = %v, want 2", r.events)
	}

	if res, err := r.reg.Remove(wire.ProjectRequest{Name: "one"}); err != nil || res.Refused {
		t.Fatalf("remove = %+v, %v", res, err)
	}
	if len(r.events) != 3 {
		t.Fatalf("events after remove = %v, want 3", r.events)
	}
	if len(r.listed[2]) != 0 {
		t.Errorf("project list at the remove publish = %v, want empty", r.listed[2])
	}
}

func TestRegistryPublish_NothingOnARefusalOrAnExistingProject(t *testing.T) {
	t.Parallel()
	r := newPublishRig(t)
	path := t.TempDir()
	r.add(t, "one", path)
	before := len(r.events)

	if res := r.add(t, "two", "relative/path"); !res.Refused {
		t.Fatalf("relative add = %+v, want refused", res)
	}
	if res := r.add(t, "one", path); !res.Existing {
		t.Fatalf("second add = %+v, want existing", res)
	}
	if res, err := r.reg.Remove(wire.ProjectRequest{Name: "nope"}); err != nil || !res.Refused {
		t.Fatalf("remove unknown = %+v, %v, want refused", res, err)
	}
	if res, err := r.reg.SetPath(wire.ProjectRequest{Name: "nope", Path: path}); err != nil || !res.Refused {
		t.Fatalf("set path unknown = %+v, %v, want refused", res, err)
	}
	if len(r.events) != before {
		t.Errorf("events = %v, a refusal or an existing add must publish none", r.events[before:])
	}
}

func TestRegistryPublish_NilPublishIsTolerated(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	reg := NewRegistry(func() Env { return Env{TicketStore: store} }, nil, nil, nil, nil, noBusy{}, nil)
	if res, err := reg.Add(ops.AddProjectRequest{Path: t.TempDir(), Name: "one", VCS: config.VCSNone}); err != nil || res.Refused {
		t.Fatalf("add = %+v, %v", res, err)
	}
	if res, err := reg.SetPath(wire.ProjectRequest{Name: "one", Path: t.TempDir()}); err != nil || res.Refused {
		t.Fatalf("set path = %+v, %v", res, err)
	}
	if res, err := reg.Remove(wire.ProjectRequest{Name: "one"}); err != nil || res.Refused {
		t.Fatalf("remove = %+v, %v", res, err)
	}
}
