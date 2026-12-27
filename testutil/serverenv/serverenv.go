// Package serverenv keeps a developer's real home and gx data out of a test
// server. It must not import server: that package's own tests use it.
package serverenv

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/claudeenv"
)

// Dirs are the server.Config values that otherwise default to the real home.
type Dirs struct {
	Env              []string
	SessionsDir      string
	ConversationsDir string
}

// In builds Dirs under root, an existing temp dir of the test that is short
// enough for the unix sockets below SessionsDir. Env is the process env with a
// poisoned home, a clean Claude config, no CODEX_HOME (so Codex falls back to
// the poisoned home), an XDG state home under root and git maintenance off.
func In(t testing.TB, root string) Dirs {
	t.Helper()
	xdgState := filepath.Join(root, "xdg-state")
	if err := os.MkdirAll(xdgState, 0o755); err != nil {
		t.Fatal(err)
	}
	// Product code creates two repos in a server test, the ticket store and the
	// docs folder; without this their commits start detached auto maintenance.
	inherited := slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "CODEX_HOME=") })
	env := git.WithMaintenanceOff(inherited)
	env = append(env, claudeenv.In(filepath.Join(root, "claude-home"))...)
	// Last, so claudeenv.In's empty XDG_STATE_HOME doesn't win.
	env = append(env, "XDG_STATE_HOME="+xdgState)
	return Dirs{
		Env:              env,
		SessionsDir:      filepath.Join(root, "sessions"),
		ConversationsDir: filepath.Join(root, "conversations"),
	}
}

// Isolate returns cfg, a server.Config, with each unset field of Dirs filled
// from a temp dir that lasts as long as the test, and the limits reading timer
// off unless cfg sets its interval: a reading runs the real claude and codex.
// envguard requires it around the config of every server.New in server tests.
func Isolate[C any](t testing.TB, cfg C) C {
	t.Helper()
	root, err := testutil.ShortTempDir("gxe")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	dirs := reflect.ValueOf(In(t, root))
	target := reflect.ValueOf(&cfg).Elem()
	for i := range dirs.NumField() {
		// A field C lacks panics here, so a rename cannot leave it unisolated.
		if f := target.FieldByName(dirs.Type().Field(i).Name); f.IsZero() {
			f.Set(dirs.Field(i))
		}
	}
	// Negative is off; zero would mean the server's default rate.
	if f := target.FieldByName("LimitsReadInterval"); f.IsZero() {
		f.SetInt(-1)
	}
	// The login checks run claude and security, which may be the real ones.
	if f := target.FieldByName("ClaudeLogin"); f.IsValid() && f.IsZero() {
		f.FieldByName("Off").SetBool(true)
	}
	return cfg
}
