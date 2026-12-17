package projects

import (
	"path/filepath"
	"testing"

	"github.com/elentok/gx/tickets"
)

func TestCodexHomeOf_IsTheSavedHomeElseThePersons(t *testing.T) {
	t.Parallel()
	home, saved := t.TempDir(), t.TempDir()
	persons := filepath.Join(home, ".codex")
	addr := tickets.Address{Project: "proj", Epic: "epic-a", ID: "01"}
	hook := func(value string) func(tickets.Address) (string, error) {
		return func(tickets.Address) (string, error) { return value, nil }
	}
	for name, tc := range map[string]struct {
		hook func(tickets.Address) (string, error)
		want string
	}{
		"no hook":       {nil, persons},
		"nothing saved": {hook(""), persons},
		"a saved home":  {hook(saved), saved},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			reg := NewRegistry(func() Env { return Env{Env: []string{"HOME=" + home}} }, nil, nil, nil, nil, nil, nil)
			reg.SetSavedCodexHome(tc.hook)
			if got, err := reg.CodexHomeOf(addr); err != nil || got != tc.want {
				t.Errorf("CodexHomeOf = %q, %v; want %q", got, err, tc.want)
			}
			if got := reg.DefaultDepsFor(addr).SessionHomes.Codex; got != tc.want {
				t.Errorf("SessionHomes.Codex = %q, want %q", got, tc.want)
			}
		})
	}
}
