package tuiclaude

import . "github.com/elentok/gx/testutil/agentfake"

import (
	"strings"
	"testing"

	"github.com/elentok/gx/agentrunner/claudeui"
)

func TestAskScreen_PreviewRowsParseWithTheCursor(t *testing.T) {
	t.Parallel()
	q := AskQuestion{Header: "Layout", Question: "Which layout?", Options: []AskOption{
		{Label: "Sidebar", Preview: "one\n  two\nthree\nfour\nfive"},
		{Label: "Grid", Preview: "cells"},
	}}
	u := &askUI{spec: AskScreen{Questions: []AskQuestion{q}}, done: make([]bool, 1), typed: make([]string, 1), checked: [][]bool{make([]bool, 3)}}
	for _, tc := range []struct {
		move, highlighted int
		cursor            claudeui.AskCursor
	}{
		{0, 0, claudeui.AskCursorOption},
		{1, 1, claudeui.AskCursorOption},
		{1, 1, claudeui.AskCursorChat},
		{1, 1, claudeui.AskCursorChat},
		{-1, 1, claudeui.AskCursorOption},
		{-1, 0, claudeui.AskCursorOption},
	} {
		u.move(tc.move)
		d, ok := claudeui.ParseAskDialog(u.rows())
		if !ok || d.Preview == nil || len(d.Options) != 2 || d.Cursor != tc.cursor ||
			d.Preview.Highlighted != tc.highlighted || d.Preview.Text != q.Options[tc.highlighted].Preview {
			t.Errorf("after move %d: parsed %+v %+v, %v from %q", tc.move, d, d.Preview, ok, u.rows())
		}
	}
}

func TestAskScreen_PreviewNoteFieldTakesTheKeys(t *testing.T) {
	t.Parallel()
	q := AskQuestion{Header: "Layout", Question: "Which layout?", Options: []AskOption{
		{Label: "Sidebar", Preview: "one"}, {Label: "Grid", Preview: "cells"},
	}}
	u := &askUI{spec: AskScreen{Questions: []AskQuestion{q}}, done: make([]bool, 1), typed: make([]string, 1), checked: [][]bool{make([]bool, 3)}, notes: map[int]string{}}
	press := func(keys string) {
		t.Helper()
		for _, b := range []byte(keys) {
			if err := u.key(nil, b); err != nil {
				t.Fatal(err)
			}
		}
	}
	const note = "2 columns, with a left one narrow enough for phones"
	press("2n" + note)
	u.move(-1)
	for _, u.spec.Panel = range []bool{false, true} {
		rows := u.rows()
		d, ok := claudeui.ParseAskDialog(rows)
		if !ok || d.Preview == nil || !d.Preview.NoteOpen || d.CursorIndex != 1 || claudeui.Normalize(d.Preview.Note) != note {
			t.Errorf("panel %v: parsed %+v %+v, %v from %q", u.spec.Panel, d, d.Preview, ok, rows)
		}
		last := rows[len(rows)-1]
		if wrapped := !strings.Contains(last, "to navigate"); wrapped != u.spec.Panel {
			t.Errorf("panel %v: footer ends %q", u.spec.Panel, last)
		}
	}
}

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
