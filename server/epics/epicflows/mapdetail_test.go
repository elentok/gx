package epicflows_test

import (
	"github.com/elentok/gx/server/servertest/rigs"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server/wire"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func TestEpicDetail_MapProgress(t *testing.T) {
	t.Parallel()
	repo := testutil.TempRepo(t)
	mapMD := func(front, body string) string { return "---\nstatus: open\nkind: map\n" + front + "---\n" + body }
	done := map[string]string{"01-a.md": rigs.IssueMD("01", "done", "", "A")}
	findings := "\n## Review findings\n\n- [x] a\n- [x] b\n- [ ] c\n- [ ] d\n- [ ] e\n"
	checked := "\n## Review findings\n\n- [x] a\n"

	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "m-chart", mapMD("design_step: chart\n", ""), done)
		rigs.WriteEpicFiles(t, store, "m-claimed", mapMD("design_step: resolve-tickets\n", ""), map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "", "A"),
			"02-b.md": rigs.IssueMD("02", "claimed", "", "B"),
			"03-c.md": rigs.IssueMD("03", "open", "blocked_by: [\"02\"]\n", "C"),
		})

		rigs.WriteEpicFiles(t, store, "m-frontier", mapMD("design_step: resolve-tickets\n", ""), map[string]string{
			"01-a.md": rigs.IssueMD("01", "open", "", "A"),
			"02-b.md": rigs.IssueMD("02", "open", "blocked_by: [\"01\"]\n", "B"),
		})

		rigs.WriteEpicFiles(t, store, "m-fog", mapMD("design_step: resolve-tickets\n", "\n## Not yet specified\n\n- the schema\n"), done)
		rigs.WriteEpicFiles(t, store, "m-grill", mapMD("design_step: grill-findings\n", findings), done)
		rigs.WriteEpicFiles(t, store, "m-create", mapMD("design_step: create-tickets\n"+spec.SlicesMeta("m-create-impl"), checked), done)
		rigs.WriteEpicFiles(t, store, "m-create-impl", "---\nstatus: draft\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "open", "", "A"),
			"02-b.md": rigs.IssueMD("02", "open", "", "B"),
		})

		rigs.WriteEpicFiles(t, store, "m-create2", mapMD("design_step: create-tickets\n"+spec.SlicesMeta("m-create2-impl", "m-create2-part-2"), checked), done)
		rigs.WriteEpicFiles(t, store, "m-create2-impl", "---\nstatus: draft\n---\n", map[string]string{
			"01-a.md": rigs.IssueMD("01", "open", "", "A"),
			"02-b.md": rigs.IssueMD("02", "open", "", "B"),
		})
		rigs.WriteEpicFiles(t, store, "m-create2-part-2", "---\nstatus: draft\n---\n", map[string]string{
			"01-c.md": rigs.IssueMD("01", "open", "", "C"),
			"02-d.md": rigs.IssueMD("02", "open", "", "D"),
			"03-e.md": rigs.IssueMD("03", "open", "", "E"),
		})

		rigs.WriteEpicFiles(t, store, "m-back", mapMD("design_step: resolve-tickets\n", checked), map[string]string{
			"01-a.md": rigs.IssueMD("01", "done", "", "A"),
			"02-b.md": rigs.IssueMD("02", "open", "", "B"),
		})

		servertest.SetProjectRepoNoAutoMerge(t, store, "proj", repo)
	})

	detail := func(epic string) wire.EpicDetail {
		t.Helper()
		code, d, body := getEpicDetail(t, h, base, "proj:"+epic)
		if code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", epic, code, body)
		}
		return d
	}
	current := func(d wire.EpicDetail) (done int, label string) {
		for _, s := range d.Steps {
			switch s.State {
			case wire.MapStepDone:
				done++
			case wire.MapStepCurrent:
				label = s.Label
			}
		}
		return done, label
	}

	cases := []struct {
		epic  string
		done  int
		label string
	}{
		{"m-chart", 0, "Chart · confirm destination"},
		{"m-claimed", 1, "Resolve tickets"},
		{"m-frontier", 1, "Resolve tickets"},
		{"m-fog", 1, "Resolve tickets · fog left"},
		{"m-grill", 4, "Grill findings · 2 of 5"},
		{"m-create", 5, "Create tickets · 2 tickets published"},
		{"m-create2", 5, "Create tickets · 5 tickets published"},
		{"m-back", 1, "Resolve tickets"},
	}
	for _, c := range cases {
		d := detail(c.epic)
		if len(d.Steps) != 8 {
			t.Fatalf("%s: %d steps, want 8", c.epic, len(d.Steps))
		}
		if done, label := current(d); done != c.done || label != c.label {
			t.Errorf("%s: %d done, current %q; want %d, %q (%+v)", c.epic, done, label, c.done, c.label, d.Steps)
		}
	}

	back := detail("m-back")
	if spec := back.Steps[2]; spec.Step != wire.ProgressSpec || spec.State != wire.MapStepTodo {
		t.Errorf("sent-back Spec step = %+v, want todo", spec)
	}

	claimed := detail("m-claimed")
	if r := rowOf(t, claimed, "proj:m-claimed/02"); !r.Current || r.Blocked {
		t.Errorf("claimed row = %+v, want current", r)
	}
	if r := rowOf(t, claimed, "proj:m-claimed/03"); r.Current || !r.Blocked {
		t.Errorf("blocked row = %+v, want blocked, not current", r)
	}
	frontier := detail("m-frontier")
	if r := rowOf(t, frontier, "proj:m-frontier/01"); !r.Current || r.Blocked {
		t.Errorf("frontier row = %+v, want current", r)
	}
	if r := rowOf(t, frontier, "proj:m-frontier/02"); r.Current || !r.Blocked {
		t.Errorf("blocked row = %+v, want blocked", r)
	}

	if got := detail("m-create").Slices; len(got) != 1 || got[0].Address != "proj:m-create-impl" || !got[0].Exists || got[0].Archived {
		t.Errorf("slices = %+v", got)
	}
	if got := detail("m-chart").Slices; len(got) != 0 {
		t.Errorf("slices before the impl epic exists = %+v", got)
	}
	_, _, raw := getEpicDetail(t, h, base, "proj:m-create")
	for _, key := range []string{"impl_address", "impl_exists", "impl_archived", "impl_retro"} {
		if strings.Contains(raw, `"`+key+`"`) {
			t.Errorf("epic detail still has %s: %s", key, raw)
		}
	}
}

func TestEpicDetail_MapSections(t *testing.T) {
	t.Parallel()
	const md = "---\nstatus: open\nkind: map\n---\nintro\n\n## Destination\n\nShip it.\n\n" +
		"## Empty\n\n## Comment only\n\n<!-- a\nnote -->\n\n## Notes\n\n<!-- hint -->\nSee this.\n\nImages: aaaaaaaa\n"
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "live-map", md, nil)
		rigs.WriteEpicFiles(t, store, ".archive/old-map", md, nil)
	})
	want := []wire.MapSection{
		{Heading: "Destination", Markdown: "Ship it."},
		{Heading: "Notes", Markdown: "<!-- hint -->\nSee this.\n\nImages: aaaaaaaa"},
	}

	_, live, _ := getEpicDetail(t, h, base, "proj:live-map")
	for name, d := range map[string]wire.EpicDetail{"live": live, "archived": archivedDetail(t, h, base, "proj:old-map")} {
		if !slices.Equal(d.Sections, want) {
			t.Errorf("%s sections = %+v, want %+v", name, d.Sections, want)
		}
	}
}

func TestEpicDetail_LoopEpicReportsDraft(t *testing.T) {
	t.Parallel()
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "draft-loop", "---\nstatus: draft\n---\n", map[string]string{"01-a.md": rigs.IssueMD("01", "open", "", "A")})
		rigs.WriteEpicFiles(t, store, "open-loop", "---\nstatus: open\n---\n", map[string]string{"01-a.md": rigs.IssueMD("01", "open", "", "A")})
	})

	for epic, want := range map[string]bool{"draft-loop": true, "open-loop": false} {
		if _, d, _ := getEpicDetail(t, h, base, "proj:"+epic); d.Draft != want {
			t.Errorf("%s: Draft = %v, want %v", epic, d.Draft, want)
		}
	}
}
