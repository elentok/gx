package project

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
)

func TestProjectFolders_PrintsNamesAndJSON(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	for _, d := range []string{"code/app", "code/plain"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h := servertest.Start(t, func(c *server.Config) { c.Env = append(c.Env, "HOME="+home) })
	d := Deps{Env: cmdbase.Env{NewClient: func() (*apiclient.Client, error) { return h.Client, nil }}}

	run := func(args ...string) string {
		t.Helper()
		var out bytes.Buffer
		cmd := New(d)
		cmd.SetOut(&out)
		cmd.SetArgs(append([]string{"folders"}, args...))
		if err := cmd.ExecuteContext(context.Background()); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	if got, want := run("~/code/"), "app\nplain\n"; got != want {
		t.Errorf("~/code/ = %q, want %q", got, want)
	}
	if got := run("/etc/"); got != "" {
		t.Errorf("/etc/ = %q, want nothing", got)
	}
	var js struct {
		Home    string
		Entries []struct{ Name, Path string }
	}
	if err := json.Unmarshal([]byte(run("--json", "~/code/a")), &js); err != nil {
		t.Fatal(err)
	}
	if js.Home != home || len(js.Entries) != 1 || js.Entries[0].Name != "app" || js.Entries[0].Path != filepath.Join(home, "code", "app") {
		t.Errorf("json = %+v, want home %q and entry app", js, home)
	}
}
