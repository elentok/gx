package mockcapture

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/net/html/atom"
)

func TestShipGateData_Classes(t *testing.T) {
	rows := readShipGateClassCases(t)
	if len(rows) == 0 {
		t.Fatal("no class rows")
	}
	for _, row := range rows {
		t.Run(row.ID, func(t *testing.T) {
			if _, err := os.Stat(filepath.Join(shipGateDir, "mocks", row.Mock)); err != nil {
				t.Fatal(err)
			}
			doc := checkCaseSnapshot(t, filepath.Join(shipGateDir, "snapshots", row.Snapshot))
			hooks := make(map[string]int)
			hasStyle := false
			for n := range doc.Descendants() {
				hasStyle = hasStyle || n.DataAtom == atom.Style
				if part, ok := attr(n, "data-mock-part"); ok {
					hooks[part]++
				}
			}
			if !hasStyle {
				t.Error("snapshot has no inlined style")
			}
			if hook := row.HookInjected; hook != nil && hooks[hook.Part] != 1 {
				t.Errorf("hook %q occurs %d times, want 1", hook.Part, hooks[hook.Part])
			}
			for _, hook := range row.AdditionalHooks {
				if hooks[hook.Part] != 1 {
					t.Errorf("hook %q occurs %d times, want 1", hook.Part, hooks[hook.Part])
				}
			}
			if row.ID == "30a" && hooks["commits-button"] != 0 {
				t.Errorf("hook %q occurs %d times, want 0", "commits-button", hooks["commits-button"])
			}
			if row.ID == "94a3" {
				for _, part := range []string{
					"page", "show-more",
					"judge-stats-page-counts-", "judge-a-waiting-epic-hid",
					"judge-archive-page-loses", "judge-question-card-lose",
					"judge-backup-script-skip", "judge-3-follow-ups-waiti",
				} {
					if hooks[part] != 0 {
						t.Errorf("historically missing hook %q occurs %d times, want 0", part, hooks[part])
					}
				}
			}
		})
	}
}

func TestShipGate_37dNamesFontFamilyGap(t *testing.T) {
	for _, c := range readShipGateClassCases(t) {
		if c.ID != "37d" {
			continue
		}
		if !slices.ContainsFunc(c.Expect, func(f shipGateFinding) bool {
			return f.Part == "reason" && f.Property == "code[1] element"
		}) {
			t.Error("37d lost its reason/code[1] element expectation")
		}
		i := slices.IndexFunc(c.KnownGap, func(g shipGateGap) bool {
			return g.Part == "reason" && g.Property == "font-family"
		})
		switch {
		case i < 0:
			t.Error("37d has no known gap for reason/font-family")
		case c.KnownGap[i].Required:
			t.Error("37d gap reason/font-family must not be required")
		case c.KnownGap[i].Reason == "":
			t.Error("37d gap reason/font-family has no reason")
		}
		return
	}
	t.Fatal("no 37d class pair")
}

func readShipGateClassCases(t *testing.T) []shipGateCase {
	t.Helper()
	return slices.DeleteFunc(readShipGateManifest(t), func(c shipGateCase) bool { return c.Ticket == "" })
}
