package fixturectl

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/browsersession"
	"github.com/elentok/gx/testutil/gxfixture/output"
)

func TestEnv_PrintsShellEnvOfRunningFixture(t *testing.T) {
	base := t.TempDir()
	writeRecord(t, base, "gxf1", `{"pid":11,"scenario":"ready","worktree":"/w/mine"}`)
	t.Setenv(browsersession.DirEnv, "/callers/list")
	want := output.Output{PID: 11, WebURL: "http://127.0.0.1:1", Gx: "/bin/gx"}
	if err := WriteOutput(base+"/gxf1", want); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	err := printEnv(&buf, "11", false, "/w/mine", []string{base}, time.Minute, func() { t.Fatal("waited") })
	if err != nil {
		t.Fatal(err)
	}
	want.Env = []string{browsersession.DirEnv + "=/callers/list"}
	if buf.String() != want.ShellEnv() {
		t.Fatalf("printed %q, want %q", buf.String(), want.ShellEnv())
	}
}

// Another session started the fixture, so its folder and name are stored.
func TestEnv_PrintsTheCallersBrowserFolderAndName(t *testing.T) {
	t.Setenv(browsersession.DirEnv, "/callers/list")
	base := t.TempDir()
	writeRecord(t, base, "gxf1", `{"pid":11,"scenario":"ready","worktree":"/w/mine"}`)
	stored := output.Output{
		PID: 11, Worktree: "/w/mine", BrowserSession: "mine-other",
		Env: []string{"HOME=/tmp/h", browsersession.DirEnv + "=/starters/list"},
	}
	if err := WriteOutput(base+"/gxf1", stored); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := printEnv(&buf, "11", false, "/w/mine", []string{base}, time.Minute, func() { t.Fatal("waited") }); err != nil {
		t.Fatal(err)
	}
	name, _, err := browsersession.Current("/w/mine")
	if err != nil {
		t.Fatal(err)
	}
	printed := buf.String()
	for _, line := range []string{
		"export HOME='/tmp/h'\n",
		"export " + browsersession.DirEnv + "='/callers/list'\n",
		"export GXF_BROWSER_SESSION='" + name + "'\n",
	} {
		if !strings.Contains(printed, line) {
			t.Errorf("printed lacks %q:\n%s", line, printed)
		}
	}
	if strings.Contains(printed, "/starters/list") || !strings.HasPrefix(name, "mine-") {
		t.Errorf("name = %q, printed:\n%s", name, printed)
	}
}

func TestEnv_ShowSecretsAddsTheSecretsTheFixtureHas(t *testing.T) {
	t.Setenv(browsersession.DirEnv, "/callers/list")
	const cookie = "export GXF_WEB_COOKIE='name=c'\n"
	const password = "export GXF_WEB_PASSWORD='p'\n"
	const totp = "export GXF_WEB_TOTP_SECRET='s'\n"
	tests := []struct {
		name        string
		out         output.Output
		showSecrets bool
		want        string
	}{
		{"without the flag", output.Output{CookieName: "name", Cookie: "c", Password: "p", TOTPSecret: "s"}, false, ""},
		{"all three", output.Output{CookieName: "name", Cookie: "c", Password: "p", TOTPSecret: "s"}, true, cookie + password + totp},
		{"no cookie", output.Output{CookieName: "name", Password: "p", TOTPSecret: "s"}, true, password + totp},
		{"setup pending", output.Output{CookieName: "name", TOTPSecret: "s"}, true, totp},
		{"totp off", output.Output{CookieName: "name", Cookie: "c", Password: "p"}, true, cookie + password},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base := t.TempDir()
			writeRecord(t, base, "gxf1", `{"pid":11,"scenario":"ready","worktree":"/w/mine"}`)
			tt.out.PID = 11
			if err := WriteOutput(base+"/gxf1", tt.out); err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			if err := printEnv(&buf, "11", tt.showSecrets, "/w/mine", []string{base}, time.Minute, func() { t.Fatal("waited") }); err != nil {
				t.Fatal(err)
			}
			tt.out.Env = []string{browsersession.DirEnv + "=/callers/list"}
			if want := tt.out.ShellEnv() + tt.want; buf.String() != want {
				t.Errorf("printed %q, want %q", buf.String(), want)
			}
		})
	}
}

func TestEnv_Refusals(t *testing.T) {
	base := t.TempDir()
	writeRecord(t, base, "gxf1", `{"pid":33,"scenario":"empty","worktree":"/w/mine"}`)
	writeRecord(t, base, "gxf2", `{"pid":44,"scenario":"empty","worktree":"/w/mine"}`)
	tests := []struct{ name, target, want string }{
		{"no match", "design", "no running fixture"},
		{"several matches", "empty", "33, 44"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := printEnv(&buf, tt.target, false, "/w/mine", []string{base}, time.Minute, func() { t.Fatal("waited") })
			if err == nil || !bytes.Contains([]byte(err.Error()), []byte(tt.want)) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
			if buf.Len() != 0 {
				t.Fatalf("printed %q on error", buf.String())
			}
		})
	}
}
