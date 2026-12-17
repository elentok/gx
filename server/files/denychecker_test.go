package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestNewGxDirs(t *testing.T) {
	env := []string{"HOME=/h", "XDG_DATA_HOME=/xdg"}
	got := NewGxDirs(env, "/s", "/se", "/co", "/cfg/config.json", "/store")
	want := GxDirs{
		State: "/s", Sessions: "/se", Conversations: "/co",
		ConfigPath: "/cfg/config.json", TicketsStore: "/store", Data: "/xdg/gx",
	}
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if got := NewGxDirs(nil, "/s", "", "", "", ""); got.Data != "" {
		t.Fatalf("env without HOME must leave Data empty, got %q", got.Data)
	}
}

func TestDeniedDir(t *testing.T) {
	e := newEnv(t)
	c := NewDenyChecker(GxDirs{
		State: e.state, Data: e.data, TicketsStore: e.store,
		ConfigPath: filepath.Join(e.base, "config", "config.json"),
	})
	if c.BuiltinRoots != nil || c.ExtraRoots != nil || c.TempRoots != nil {
		t.Fatal("the deny checker must carry no roots")
	}
	plain := filepath.Join(e.base, "home", "code")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(e.base, "home", "tostate")
	if err := os.Symlink(e.state, link); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		desc, path string
		want       bool
	}{
		{"inside a gx dir", filepath.Join(e.state, "sessions"), true},
		{"the config folder", filepath.Join(e.base, "config"), true},
		{"the data dir", e.data, true},
		{"the tickets store is excepted", e.store, false},
		{"a secret folder", filepath.Join(e.base, "home", ".ssh"), true},
		{"a normal folder", plain, false},
		{"a link to a denied folder", link, true},
	} {
		if got := c.DeniedDir(tc.path); got != tc.want {
			t.Errorf("%s: DeniedDir(%q) = %v, want %v", tc.desc, tc.path, got, tc.want)
		}
	}
}
