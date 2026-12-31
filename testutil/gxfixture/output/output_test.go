package output

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestOutput_PublicJSONDropsTheSecrets(t *testing.T) {
	out := Output{
		WebURL:     "http://127.0.0.1:1/?a=1&b=<2>",
		CookieName: "gx_session",
		Cookie:     "cookie-value",
		Password:   "password-value",
		TOTPSecret: "totp-value",
	}

	raw, err := out.PublicJSON()
	if err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"cookie", "password", "totp_secret"} {
		if _, ok := got[key]; ok {
			t.Errorf("holds the key %q:\n%s", key, raw)
		}
	}
	for _, value := range []string{out.Cookie, out.Password, out.TOTPSecret} {
		if strings.Contains(string(raw), value) {
			t.Errorf("holds the value %q:\n%s", value, raw)
		}
	}
	if want := `"web_url": "` + out.WebURL + `"`; !strings.Contains(string(raw), want) {
		t.Errorf("lacks %s:\n%s", want, raw)
	}
}

func TestOutput_ShellEnvLeavesOutRouteNamedPages(t *testing.T) {
	out := Output{Pages: map[string]string{"home": "u", "#/x?state=a": "u#/y"}}

	env := out.ShellEnv()

	if strings.Contains(env, "GXF_PAGE_#") || !strings.Contains(env, "GXF_PAGE_HOME=") {
		t.Errorf("want only the pages a shell can name:\n%s", env)
	}
}

func TestOutput_WritesSeededAtAsGiven(t *testing.T) {
	at := time.Date(2026, 12, 17, 10, 30, 0, 0, time.UTC)

	raw, err := json.Marshal(Output{SeededAt: at})
	if err != nil {
		t.Fatal(err)
	}

	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got["seeded_at"] != "2026-12-17T10:30:00Z" {
		t.Fatalf("seeded_at = %v, want 2026-12-17T10:30:00Z", got["seeded_at"])
	}
}
