package web_test

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire/ops"
)

// folderEnv starts a web server whose HOME holds a fixed tree of folders.
func folderEnv(t *testing.T) (h *servertest.Harness, webURL, home string) {
	t.Helper()
	raw := t.TempDir() // unresolved on macOS: /var is a link to /private/var
	mk := func(rel string) {
		if err := os.MkdirAll(filepath.Join(raw, rel), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"code/app", "code/plain", ".cache", ".ssh", ".local/share/other", ".local/share/gx/tickets/proj"} {
		mk(d)
	}
	if err := os.WriteFile(filepath.Join(raw, "code", "readme.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, target := range map[string]string{"w": "code", "toroot": "/", "tossh": ".ssh"} {
		if err := os.Symlink(target, filepath.Join(raw, name)); err != nil {
			t.Fatal(err)
		}
	}
	store := filepath.Join(raw, ".local/share/gx/tickets")
	h = servertest.StartWithStore(t, store, func(c *server.Config) {
		c.WebAddr = "127.0.0.1:0"
		c.Env = append(c.Env, "HOME="+raw, "XDG_DATA_HOME="+filepath.Join(raw, ".local/share"))
	})
	hs, err := h.Client.Handshake(context.Background())
	if err != nil || hs.WebURL == "" {
		t.Fatalf("handshake = %+v, %v", hs, err)
	}
	// The reply carries HOME as the server env holds it, unresolved: on macOS
	// the temp dir sits behind a link, and the folder rules resolve it themselves.
	return h, hs.WebURL, raw
}

func TestWeb_FolderCompletion(t *testing.T) {
	t.Parallel()
	h, base, home := folderEnv(t)
	complete := func(typed string) ops.FolderCompletion {
		t.Helper()
		status, body := servertest.WebDo(t, h, "GET", servertest.WebBase(base)+"/v1/projects/folders?"+url.Values{"path": {typed}}.Encode())
		if status != 200 {
			t.Fatalf("%q: status %d: %s", typed, status, body)
		}
		var res ops.FolderCompletion
		if err := json.Unmarshal([]byte(body), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	names := func(typed string) []string {
		out := []string{}
		for _, e := range complete(typed).Entries {
			out = append(out, e.Name)
		}
		return out
	}

	for _, tc := range []struct {
		desc, typed string
		want        []string
	}{
		{"tilde lists folders, never files, sorted", "~/code/", []string{"app", "plain"}},
		{"prefix matches the start of the name", "~/code/a", []string{"app"}},
		{"hidden folders and secret folders are not listed", "~/", []string{"code", "w"}},
		{"hidden folders are listed after a dot, secret ones never", "~/.", []string{".cache", ".local"}},
		{"a relative path answers empty", "code/", []string{}},
		{"outside home answers empty", "/etc/", []string{}},
		{"dot-dot out of home answers empty", "~/../", []string{}},
		{"a link to a folder lists its children", "~/w/", []string{"app", "plain"}},
		{"links to / and to .ssh are not listed", "~/t", []string{}},
		{"a secret folder lists nothing", "~/.ssh/", []string{}},
		{"gx's data folder lists nothing", "~/.local/share/gx/", []string{}},
		{"gx's data folder is not listed", "~/.local/share/", []string{"other"}},
		{"the tickets store typed in full still lists", "~/.local/share/gx/tickets/", []string{"proj", "scratch"}},
		{"a missing folder answers empty", "~/nope/", []string{}},
	} {
		t.Run(tc.desc, func(t *testing.T) {
			if got := names(tc.typed); !slices.Equal(got, tc.want) {
				t.Errorf("names(%q) = %v, want %v", tc.typed, got, tc.want)
			}
		})
	}

	res := complete("~/code/a")
	want := ops.FolderEntry{Name: "app", Path: filepath.Join(home, "code", "app")}
	if res.Home != home || len(res.Entries) != 1 || res.Entries[0] != want {
		t.Errorf("reply = %+v, want home %q and entry %+v", res, home, want)
	}
}
