package settingsapi

import (
	"bytes"
	"crypto/tls"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

const strictKeyName = "server.web.strict-tls"

var (
	refusedConn  = &tls.ConnectionState{Version: tls.VersionTLS12, CurveID: tls.X25519}
	acceptedConn = &tls.ConnectionState{Version: tls.VersionTLS13, CurveID: tls.X25519MLKEM768}
)

func strictGuardPost(t *testing.T, path string, st *tls.ConnectionState, changes ...ops.SettingChange) ops.SettingsWriteResult {
	t.Helper()
	return postStrict(t, newWriter(path), "", st, changes...)
}

func postStrict(t *testing.T, w *Writer, project string, st *tls.ConnectionState, changes ...ops.SettingChange) ops.SettingsWriteResult {
	t.Helper()
	var handler http.HandlerFunc
	for _, rt := range Routes(func() *Writer { return w }, func() []string { return nil }, func() wire.ReloadResult { return wire.ReloadResult{} }) {
		if rt.Pattern == "POST /v1/settings" {
			handler = rt.Handler
		}
	}
	body, err := json.Marshal(ops.SettingsWriteRequest{Project: project, Changes: changes})
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/v1/settings", bytes.NewReader(body))
	req.TLS = st
	rec := httptest.NewRecorder()
	handler(rec, req)
	var res ops.SettingsWriteResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func strictChange(v string) ops.SettingChange {
	return ops.SettingChange{Key: strictKeyName, Value: json.RawMessage(v)}
}

func TestStrictGuardRefusesLockout(t *testing.T) {
	cases := map[string][]ops.SettingChange{
		"value true": {strictChange("true")},
		"remove":     {{Key: strictKeyName, Remove: true}},
		"batch":      {strictChange("true"), {Key: "execution-queue.max-agents", Value: json.RawMessage("4")}},
	}
	for name, changes := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			writeFile(t, path, "{}\n")
			res := strictGuardPost(t, path, refusedConn, changes...)
			if !res.Refused || res.Reason != "This browser would be locked out by strict mode." {
				t.Fatalf("result = %+v, want lockout refusal", res)
			}
			if len(res.Keys) != 1 || res.Keys[0] != strictKeyName {
				t.Errorf("keys = %v", res.Keys)
			}
			if got := readFile(t, path); got != "{}\n" {
				t.Errorf("config changed: %q", got)
			}
		})
	}
}

func TestStrictGuardIgnoresProjectWrites(t *testing.T) {
	cases := map[string]ops.SettingChange{
		"value true": strictChange("true"),
		"remove":     {Key: strictKeyName, Remove: true},
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, config.ProjectFileName)
			writeFile(t, path, "{}\n")
			w := newWriter(filepath.Join(t.TempDir(), "config.json"))
			w.ProjectDir = func(string) (string, error) { return dir, nil }
			res := postStrict(t, w, "demo", refusedConn, change)
			if !res.Refused || res.Reason != "This setting cannot be set per project." {
				t.Fatalf("result = %+v, want per-project refusal", res)
			}
			if got := readFile(t, path); got != "{}\n" {
				t.Errorf("project config changed: %q", got)
			}
		})
	}
}

func TestStrictGuardAllowsSafeWrites(t *testing.T) {
	cases := map[string]struct {
		st     *tls.ConnectionState
		change ops.SettingChange
	}{
		"accepted connection": {acceptedConn, strictChange("true")},
		"accepted remove":     {acceptedConn, ops.SettingChange{Key: strictKeyName, Remove: true}},
		"value false":         {refusedConn, strictChange("false")},
		"no TLS":              {nil, strictChange("true")},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			writeFile(t, path, "{}\n")
			res := strictGuardPost(t, path, c.st, c.change)
			if res.Refused {
				t.Fatalf("refused: %+v", res)
			}
		})
	}
}
