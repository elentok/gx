package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner/claudeui"
)

func TestAskScreen_RowsParseAsTheRealDialog(t *testing.T) {
	t.Parallel()
	opts := []AskOption{{Label: "S", Description: "about S"}, {Label: "M"}}
	for name, q := range map[string]AskQuestion{
		"single": {Header: "Size", Question: "Which size?", Options: opts},
		"multi":  {Header: "Size", Question: "Which sizes?", MultiSelect: true, Options: opts},
	} {
		u := &askUI{spec: AskScreen{Questions: []AskQuestion{q, q}}, done: make([]bool, 2), typed: make([]string, 2), checked: [][]bool{make([]bool, 3), make([]bool, 3)}}
		d, ok := claudeui.ParseAskDialog(u.rows())
		if !ok || d.Multi != q.MultiSelect || len(d.Options) != 3 || d.Cursor != claudeui.AskCursorOption {
			t.Errorf("%s: parsed %+v, %v from %q", name, d, ok, u.rows())
		}
		u.spec.Panel = true
		if beside, ok := claudeui.ParseAskDialog(u.rows()); !ok || beside.ID != d.ID || !strings.Contains(u.rows()[0], "✕") {
			t.Errorf("%s: beside the panel parsed %+v, %v from %q", name, beside, ok, u.rows())
		}
		u.spec.Panel = false
		u.cur = 2
		for _, tc := range []struct {
			layout, last string
			parses       bool
		}{
			{"", "2. Cancel", true},
			{ReviewLayoutOld, "Esc to cancel", true},
			{ReviewLayoutUnreadable, "Press any key", false},
		} {
			u.spec.ReviewLayout = tc.layout
			rows := u.rows()
			if last := rows[len(rows)-1]; !strings.Contains(last, tc.last) {
				t.Errorf("%s: review %q ends %q", name, tc.layout, last)
			}
			for _, u.spec.Panel = range []bool{false, true} {
				if d, ok := claudeui.ParseAskDialog(u.rows()); ok != tc.parses || ok && !d.Review {
					t.Errorf("%s: review %q parsed %+v, %v from %q", name, tc.layout, d, ok, u.rows())
				}
			}
			u.spec.Panel = false
		}
	}
}
