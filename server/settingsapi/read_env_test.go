package settingsapi

import (
	"strings"
	"testing"
)

func TestReadEnvSkipReasons(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{"agents":{"env":["HOME=/tmp","OK=1"]}}`,
		`{"name":"proj","repo":"REPO","vcs":"git","agents":{"env":["GX_AGENT=mine"]}}`)
	resp, err := w.Read(Target{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	g := entryByKey(t, resp, "agents.env")
	if len(g.SkipReasons) != 2 || g.SkipReasons[0] == "" || g.SkipReasons[1] != "" {
		t.Errorf("global SkipReasons = %q", g.SkipReasons)
	}
	if g.GlobalSkipReasons != nil {
		t.Errorf("global read GlobalSkipReasons = %q", g.GlobalSkipReasons)
	}
	resp, err = w.Read(Target{Project: "proj"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := entryByKey(t, resp, "agents.env")
	if len(p.SkipReasons) != 1 || p.SkipReasons[0] == "" {
		t.Errorf("project SkipReasons = %q", p.SkipReasons)
	}
	if len(p.GlobalSkipReasons) != 2 || p.GlobalSkipReasons[0] == "" || p.GlobalSkipReasons[1] != "" {
		t.Errorf("GlobalSkipReasons = %q", p.GlobalSkipReasons)
	}
}

func TestReadEnvSkipReasonsRepeatAndClean(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{"agents":{"env":["A=1","A=2"]}}`, `{"name":"proj","repo":"REPO","vcs":"git"}`)
	resp, err := w.Read(Target{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r := entryByKey(t, resp, "agents.env").SkipReasons; len(r) != 2 || r[0] != "" || r[1] == "" {
		t.Errorf("SkipReasons = %q, want only the second", r)
	}
	w, _ = readFixture(t, `{"agents":{"env":["A=1"]}}`, `{"name":"proj","repo":"REPO","vcs":"git"}`)
	resp, err = w.Read(Target{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if e := entryByKey(t, resp, "agents.env"); e.SkipReasons != nil || e.GlobalSkipReasons != nil {
		t.Errorf("clean list has reasons: %+v", e)
	}
}

func TestReadEnvDescriptionIsSixBullets(t *testing.T) {
	t.Parallel()
	w, _ := readFixture(t, `{}`, `{"name":"proj","repo":"REPO","vcs":"git"}`)
	resp, err := w.Read(Target{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	e := entryByKey(t, resp, "agents.env")
	if e.Type != "env-list" {
		t.Errorf("type = %q", e.Type)
	}
	if lines := strings.Split(e.Description, "\n"); len(lines) != 6 || !strings.HasPrefix(lines[5], "- Tap a row") {
		t.Errorf("description = %q", e.Description)
	}
}
