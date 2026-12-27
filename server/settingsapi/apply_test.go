package settingsapi

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/config/registry"
)

func set(v string, key ...string) Change {
	return Change{Key: registry.Key(key...), Value: json.RawMessage(v)}
}

func remove(key ...string) Change { return Change{Key: registry.Key(key...), Remove: true} }

func TestApplyAgentsEnv(t *testing.T) {
	reg := registry.Default()
	doc := []byte(`{"agents":{"env":["HOME=/tmp","OK=1"]}}`)

	if _, err := Apply(reg, ScopeGlobal, doc, []Change{set(`["HOME=/tmp","OK=1","B=2"]`, "agents", "env")}); err != nil {
		t.Fatalf("keeping the stored entry: %v", err)
	}
	_, err := Apply(reg, ScopeGlobal, doc, []Change{set(`["HOME=/x","OK=1"]`, "agents", "env")})
	if err == nil || !strings.Contains(err.Error(), "agents.env: gx needs") {
		t.Fatalf("changed bad entry: %v", err)
	}
	if _, err := Apply(reg, ScopeGlobal, nil, []Change{set(`["GX_AGENT=x"]`, "agents", "env")}); err == nil {
		t.Fatal("GX_ name saved")
	}

	changes, _ := normaliseChanges(reg, []Change{set(`[]`, "agents", "env")})
	if !changes[0].Remove {
		t.Fatalf("empty list is not a removal: %+v", changes[0])
	}
	for _, raw := range []string{``, `"x"`, `{}`, `[1]`} {
		if _, err := Apply(reg, ScopeGlobal, doc, []Change{set(raw, "agents", "env")}); err == nil {
			t.Errorf("non-list value %q saved", raw)
		}
	}
	if _, err := Apply(reg, ScopeGlobal, doc, []Change{set(`null`, "agents", "env")}); err == nil {
		t.Fatal("null saved")
	}
	out, err := Apply(reg, ScopeGlobal, doc, []Change{set(`[]`, "agents", "env")})
	if err != nil || strings.Contains(string(out), "env") {
		t.Fatalf("empty list: %q, %v", out, err)
	}
	proj := []byte(`{"agents":{"env":["A=1"]}}`)
	if _, err := Apply(reg, ScopeProject, proj, []Change{set(`["A=1","B=2"]`, "agents", "env")}); err != nil {
		t.Fatalf("project write: %v", err)
	}
}

func TestApplySetAndRemoveKeepOrder(t *testing.T) {
	reg := registry.Default()
	doc := []byte(`{"disk-space":{"warn-below":"1G","clean-below":"1G"},"agent-runner":"pty"}`)

	out, err := Apply(reg, ScopeGlobal, doc, []Change{set(`"5m"`, "execution-queue", "waiting-slot-grace")})
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"disk-space\": {\n    \"warn-below\": \"1G\",\n    \"clean-below\": \"1G\"\n  },\n  \"agent-runner\": \"pty\",\n  \"execution-queue\": {\n    \"waiting-slot-grace\": \"5m\"\n  }\n}\n"
	if string(out) != want {
		t.Fatalf("got %q", out)
	}

	out, err = Apply(reg, ScopeGlobal, out, []Change{remove("execution-queue", "waiting-slot-grace")})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "execution-queue") || !strings.Contains(string(out), "agent-runner") {
		t.Fatalf("got %q", out)
	}
}

func TestApplyEmptyCleanupCommandIsWritten(t *testing.T) {
	out, err := Apply(registry.Default(), ScopeGlobal, []byte(`{}`), []Change{set(`[]`, "disk-space", "cleanup-command")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"cleanup-command": []`) {
		t.Fatalf("got %q", out)
	}
}

func TestApplyProjectPRTextNotes(t *testing.T) {
	reg := registry.Default()
	out, err := Apply(reg, ScopeProject, []byte(`{"name":"p"}`), []Change{set(`""`, "prompt-notes", "pr-text")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"pr-text": ""`) {
		t.Fatalf("empty notes not written: %s", out)
	}
	out, err = Apply(reg, ScopeProject, out, []Change{remove("prompt-notes", "pr-text")})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "pr-text") {
		t.Fatalf("notes not removed: %s", out)
	}
}

func TestApplyRetiredKey(t *testing.T) {
	reg := registry.Default()
	doc := []byte(`{"name":"p","skills":{"implement":"x","pr-text":"mine"}}`)
	for _, scope := range []Scope{ScopeProject, ScopeGlobal} {
		out, err := Apply(reg, scope, doc, []Change{remove("skills", "pr-text")})
		if err != nil {
			t.Fatalf("scope %d: removing a retired key: %v", scope, err)
		}
		var got map[string]any
		if err := json.Unmarshal(out, &got); err != nil {
			t.Fatal(err)
		}
		want := map[string]any{"name": "p", "skills": map[string]any{"implement": "x"}}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("scope %d: doc = %s", scope, out)
		}
	}
	for name, change := range map[string]Change{
		"set retired":         set(`"other"`, "skills", "pr-text"),
		"remove unknown":      remove("skills", "no-such"),
		"remove unknown root": remove("no-such"),
	} {
		_, err := Apply(reg, ScopeProject, doc, []Change{change})
		if r, ok := err.(*Refusal); !ok || r.Reason != "Unknown setting." {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestApplyRefusals(t *testing.T) {
	reg := registry.Default()
	docWithFull := []byte(`{}`)
	tests := []struct {
		name    string
		scope   Scope
		changes []Change
		key     string
	}{
		{"duration typo", ScopeGlobal, []Change{set(`"5mm"`, "execution-queue", "waiting-slot-grace")}, "execution-queue.waiting-slot-grace"},
		{"zero duration", ScopeGlobal, []Change{set(`"0s"`, "execution-queue", "waiting-slot-grace")}, "execution-queue.waiting-slot-grace"},
		{"bad size", ScopeGlobal, []Change{set(`"5x"`, "disk-space", "warn-below")}, "disk-space.warn-below"},
		{"enum non-member", ScopeGlobal, []Change{set(`"nope"`, "agent-runner")}, "agent-runner"},
		{"number below minimum", ScopeGlobal, []Change{set(`0`, "execution-queue", "max-agents")}, "execution-queue.max-agents"},
		{"unknown key", ScopeGlobal, []Change{set(`1`, "no-such")}, "no-such"},
		{"read-only in project", ScopeProject, []Change{set(`"x"`, "name")}, "name"},
		{"project-only in global", ScopeGlobal, []Change{set(`"main"`, "trunk")}, "trunk"},
		{"notifications in project", ScopeProject, []Change{set(`"x"`, "notifications", "telegram", "chat-id")}, "notifications.telegram.chat-id"},
		{"deep-read-cap in project", ScopeProject, []Change{set(`5`, "evolve.deep-read-cap")}, "evolve.deep-read-cap"},
		{"ignored agents sub-key in project", ScopeProject, []Change{set(`true`, "agents", "banners")}, "agents.banners"},
		{"checks without full", ScopeProject, []Change{set(`{"test":{"changed":"x"}}`, "checks")}, "checks"},
		{"two keys, one invalid", ScopeGlobal, []Change{
			set(`"5m"`, "execution-queue", "waiting-slot-grace"),
			set(`"5mm"`, "execution-queue", "waiting-slot-grace"),
		}, "execution-queue.waiting-slot-grace"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := Apply(reg, tt.scope, docWithFull, tt.changes)
			if out != nil {
				t.Fatalf("returned bytes %q", out)
			}
			r, ok := err.(*Refusal)
			if !ok {
				t.Fatalf("err = %v", err)
			}
			if len(r.Keys) != 1 || r.Keys[0].String() != tt.key || r.Reason == "" {
				t.Fatalf("refusal = %+v", r)
			}
		})
	}
}

func TestApplyRefusesAboveMaximum(t *testing.T) {
	max := 98.0
	reg := registry.New(registry.Entry{Key: registry.Key("execution-queue", "max-judges"), Type: registry.TypeNumber, Max: &max})
	out, err := Apply(reg, ScopeGlobal, []byte(`{}`), []Change{set(`99`, "execution-queue", "max-judges")})
	if out != nil {
		t.Fatalf("returned bytes %q", out)
	}
	r, ok := err.(*Refusal)
	if !ok {
		t.Fatalf("err = %v", err)
	}
	if len(r.Keys) != 1 || r.Keys[0].String() != "execution-queue.max-judges" || !strings.Contains(r.Reason, "Must be at most 98.") {
		t.Fatalf("refusal = %+v", r)
	}
}

func TestApplyChecksRefusalCarriesParseConfigMessage(t *testing.T) {
	_, err := Apply(registry.Default(), ScopeProject, []byte(`{}`), []Change{set(`{"test":{"changed":"x"}}`, "checks")})
	if err == nil || !strings.Contains(err.Error(), `"full" is required`) {
		t.Fatalf("err = %v", err)
	}
}

func TestApplyOverriddenKeyUsesProjectPath(t *testing.T) {
	out, err := Apply(registry.Default(), ScopeProject, []byte(`{}`), []Change{set(`3`, "project", "max-agents")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"max-agents": 3`) || strings.Contains(string(out), "project") {
		t.Fatalf("got %q", out)
	}
}

func TestApplyProjectFileValidationRefusal(t *testing.T) {
	reg := registry.New(registry.Entry{Key: registry.Key("landing"), Type: registry.TypeString, ProjectOnly: true})
	out, err := Apply(reg, ScopeProject, []byte(`{}`), []Change{set(`"bogus"`, "landing")})
	if out != nil || err == nil || !strings.Contains(err.Error(), "landing") {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestApplyGlobalValidateSettingRefusal(t *testing.T) {
	reg := registry.New(registry.Entry{Key: registry.Key("agent-runner"), Type: registry.TypeString})
	out, err := Apply(reg, ScopeGlobal, []byte(`{}`), []Change{set(`"bogus"`, "agent-runner")})
	if out != nil || err == nil || !strings.Contains(err.Error(), "agent-runner") {
		t.Fatalf("out=%q err=%v", out, err)
	}
}

func TestApplyHerdrSettingIsStoredAsAuto(t *testing.T) {
	reg := registry.Default()
	out, err := Apply(reg, ScopeGlobal, []byte(`{}`), []Change{set(`"herdr"`, "agent-runner")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"agent-runner": "auto"`) || strings.Contains(string(out), "herdr") {
		t.Fatalf("saved doc = %s, want agent-runner auto", out)
	}
	if _, err := Apply(reg, ScopeGlobal, []byte(`{}`), []Change{set(`"tmux"`, "agent-runner")}); err == nil {
		t.Fatal("tmux accepted, want refusal")
	}
}

func TestWriteHerdrSettingNoticeAndSavedValue(t *testing.T) {
	w := newWriter(filepath.Join(t.TempDir(), "config.json"))
	res, err := w.Write(Target{}, []Change{set(`"herdr"`, "agent-runner")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Notices) != 1 || res.Notices[0] != agentrunner.HerdrRemovedWarning {
		t.Errorf("notices = %v", res.Notices)
	}
	if got := string(res.Values["agent-runner"]); got != `"auto"` {
		t.Errorf("saved value = %s, want \"auto\"", got)
	}
}

func TestApplyCombinedOnlyFailureNamesEveryKey(t *testing.T) {
	reg := registry.New(
		registry.Entry{Key: registry.Key("checks", "test", "changed"), Type: registry.TypeString, ProjectOnly: true},
		registry.Entry{Key: registry.Key("checks", "test", "full"), Type: registry.TypeString, ProjectOnly: true},
	)
	doc := []byte(`{"checks":{"test":{"full":"a"}}}`)
	out, err := Apply(reg, ScopeProject, doc, []Change{
		set(`"x"`, "checks", "test", "changed"),
		remove("checks", "test", "full"),
	})
	if out != nil {
		t.Fatalf("returned bytes %q", out)
	}
	r, ok := err.(*Refusal)
	if !ok || len(r.Keys) != 2 {
		t.Fatalf("err = %#v", err)
	}
}

func TestApplyKindsWritesAnObjectAndKeepsNewerKinds(t *testing.T) {
	doc := []byte(`{"notification-channels":{"push":{"kinds":["disk","from-the-future"]}}}`)

	out, err := Apply(registry.Default(), ScopeGlobal, doc, []Change{set(`["long-ticket"]`, "notification-channels", "push", "kinds")})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"long-ticket": true`, `"disk": false`, `"from-the-future": true`} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("%s lacks %s", out, want)
		}
	}
}
