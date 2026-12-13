package agentenv_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/config/agentenv"
)

func TestParse(t *testing.T) {
	good := []struct{ entry, name, value string }{
		{"A=", "A", ""},
		{"A=b=c", "A", "b=c"},
		{"_x1=v", "_x1", "v"},
		{"XDG_RUNTIME_DIR=/r", "XDG_RUNTIME_DIR", "/r"},
		{"home=x", "home", "x"},
		{"gx_x=1", "gx_x", "1"},
	}
	for _, c := range good {
		name, value, err := agentenv.Parse(c.entry)
		if err != nil || name != c.name || value != c.value {
			t.Errorf("Parse(%q) = %q, %q, %v; want %q, %q", c.entry, name, value, err, c.name, c.value)
		}
	}

	bad := []struct{ entry, reason string }{
		{"=x", "name"},
		{"1BAD=x", "name"},
		{" A=x", "name"},
		{"A B=x", "name"},
		{"NOEQUALS", "there is no = after the name."},
		{"GX_ANYTHING=1", "names that start with GX_ are reserved for gx."},
		{"GX_=1", "names that start with GX_ are reserved for gx."},
		{"CLAUDE_CODE_SESSION_ID=1", "reads"},
		{"CODEX_THREAD_ID=1", "reads"},
	}
	for _, c := range bad {
		_, _, err := agentenv.Parse(c.entry)
		if err == nil || !strings.Contains(err.Error(), c.reason) {
			t.Errorf("Parse(%q) error = %v; want it to contain %q", c.entry, err, c.reason)
		}
	}

	for _, n := range []string{
		"HOME", "CLAUDE_CONFIG_DIR", "CODEX_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME",
		"XDG_CACHE_HOME", "XDG_CONFIG_HOME", "TERM", "COLORTERM", "DISABLE_AUTOUPDATER",
		"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_CHILD_SESSION",
	} {
		_, _, err := agentenv.Parse(n + "=x")
		if err == nil || err.Error() != "gx needs this name." {
			t.Errorf("Parse(%s=x) error = %v; want %q", n, err, "gx needs this name.")
		}
	}
}

func TestSkipReasons(t *testing.T) {
	got := agentenv.SkipReasons([]string{"A=1", "A=2", "DEBUG", "DEBUG=1", "HOME=x", "B=1"})
	want := []bool{false, true, true, false, true, false}
	for i, w := range want {
		if (got[i] != "") != w {
			t.Errorf("reason[%d] = %q; skipped want %v", i, got[i], w)
		}
	}
	if len(got) != 6 {
		t.Fatalf("len = %d", len(got))
	}
}

func TestBuildExpansion(t *testing.T) {
	cases := []struct {
		name            string
		server          []string
		global, project []string
		want            []string
	}{
		{"spec examples",
			[]string{"HOME=/h", "PATH=/bin"},
			[]string{"PATH=${HOME}/extra:${PATH}", "A=${NOT_SET}x", "B=$HOME"}, nil,
			[]string{"PATH=/h/extra:/bin", "A=x", "B=$HOME"}},
		{"literals stay",
			nil, []string{"A=$$", "B=${}", "C=${a-b}", "D=${", "E=${X"}, nil,
			[]string{"A=$$", "B=${}", "C=${a-b}", "D=${", "E=${X"}},
		{"dollar before ref",
			[]string{"A=v"}, []string{"B=$${A}"}, nil, []string{"B=$v"}},
		{"project sees global value",
			[]string{"PATH=/bin"},
			[]string{"PATH=/g:${PATH}"}, []string{"PATH=/p:${PATH}"},
			[]string{"PATH=/p:/g:/bin"}},
		{"global row sees global value not project",
			nil,
			[]string{"A=1", "B=${A}"}, []string{"A=2"},
			[]string{"A=2", "B=1"}},
		{"refused name still expands from server",
			[]string{"HOME=/h"}, []string{"A=${HOME}"}, nil, []string{"A=/h"}},
		{"expansion runs once",
			[]string{"X=${Y}", "Y=y"}, []string{"A=${X}"}, nil, []string{"A=${Y}"}},
		{"server env last wins",
			[]string{"X=1", "X=2"}, []string{"A=${X}"}, nil, []string{"A=2"}},
		{"project blanks global",
			nil, []string{"A=1"}, []string{"A="}, []string{"A="}},
		{"project wins once",
			nil, []string{"A=1", "B=1"}, []string{"A=2", "C=2"},
			[]string{"A=2", "B=1", "C=2"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, skipped := agentenv.Build(c.server, c.global, c.project)
			if !reflect.DeepEqual(got, c.want) || len(skipped) != 0 {
				t.Errorf("Build = %q, skipped %v; want %q", got, skipped, c.want)
			}
		})
	}
}

func TestBuildSkipped(t *testing.T) {
	got, skipped := agentenv.Build(nil,
		[]string{"A=1", "A=2", "HOME=x"},
		[]string{"A=3", "bad", "B=1", "B=2"})
	if want := []string{"A=3", "B=1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("vars = %q; want %q", got, want)
	}
	if len(skipped) != 4 {
		t.Fatalf("skipped = %v", skipped)
	}
	wantEntries := []struct {
		entry   string
		project bool
	}{{"A=2", false}, {"HOME=x", false}, {"bad", true}, {"B=2", true}}
	for i, w := range wantEntries {
		if skipped[i].Entry != w.entry || skipped[i].Project != w.project || skipped[i].Reason == "" {
			t.Errorf("skipped[%d] = %+v; want entry %q project %v with a reason", i, skipped[i], w.entry, w.project)
		}
	}
}

func TestCheckWrite(t *testing.T) {
	cases := []struct {
		name         string
		stored, next []string
		refused      string
	}{
		{"new good entry", nil, []string{"A=1"}, ""},
		{"reserved prefix", nil, []string{"GX_AGENT=x"}, "GX_"},
		{"stored bad entry stays", []string{"HOME=/tmp", "OK=1"}, []string{"HOME=/tmp", "OK=1", "B=2"}, ""},
		{"changed bad entry", []string{"HOME=/tmp"}, []string{"HOME=/x"}, "gx needs"},
		{"repeat after stored", []string{"A=1"}, []string{"A=1", "A=2"}, "earlier entry"},
		{"repeat before stored", []string{"A=1"}, []string{"A=2", "A=1"}, "earlier entry"},
		{"stored once excuses one", []string{"A=1"}, []string{"A=1", "A=1"}, "earlier entry"},
		{"hand-typed repeat, change first", []string{"A=1", "A=2"}, []string{"A=5", "A=2"}, ""},
		{"hand-typed repeat, change second", []string{"A=1", "A=2"}, []string{"A=1", "A=3"}, "earlier entry"},
	}
	for _, c := range cases {
		err := agentenv.CheckWrite(c.stored, c.next)
		switch {
		case c.refused == "" && err != nil:
			t.Errorf("%s: refused: %v", c.name, err)
		case c.refused != "" && (err == nil || !strings.Contains(err.Error(), c.refused)):
			t.Errorf("%s: err = %v, want %q", c.name, err, c.refused)
		}
	}
}
