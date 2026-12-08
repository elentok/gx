package epicflows_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/epicslice"
	"github.com/elentok/gx/tickets/oneoff"
)

const (
	retroLoop = "---\nstatus: open\n"
	retroMap  = "---\nstatus: open\nkind: map\n"
	retroEnd  = "---\n\n## Summary\n\nDid it.\n"
	// pairSlices lists pair-impl as the one Slice of the "pair" Design.
	pairSlices = "slices:\n  - epic: pair-impl\n    branch: pair-impl\n"
	oneOffsMD  = "---\nstatus: draft\n---\n"
)

// retroIssue is a Retro one-off of proj:epic.
func retroIssue(id, status, epic string) string {
	return rigs.IssueMD(id, status, "unique: "+oneoff.RetroKey("proj", epic)+"\n", "Retro")
}

// firstSliceRetro is the Retro of the Design's first Slice, nil without one.
func firstSliceRetro(d wire.EpicDetail) *epicslice.Retro {
	if len(d.Slices) == 0 {
		return nil
	}
	return d.Slices[0].Retro
}

func retroText(r *epicslice.Retro) string {
	if r == nil {
		return "none"
	}
	return string(r.State) + " " + r.Address
}

func archivedDetail(t *testing.T, h *servertest.Harness, base, address string) wire.EpicDetail {
	t.Helper()
	code, body := servertest.WebDo(t, h, http.MethodGet, base+"/v1/epics/archived/detail?address="+address)
	if code != http.StatusOK {
		t.Fatalf("status %d: %s", code, body)
	}
	var d wire.EpicDetail
	if err := json.Unmarshal([]byte(body), &d); err != nil {
		t.Fatalf("body %q: %v", body, err)
	}
	return d
}

func TestEpicDetail_RetroStateAndAddress(t *testing.T) {
	t.Parallel()
	const stamped = "evolve_ticket: proj:one-offs/90\n"
	cases := []struct {
		epic, stamps, oneOff, want string
	}{
		{epic: "queued", oneOff: "open", want: "queued proj:one-offs/01"},
		{epic: "blocked", oneOff: "open", want: "queued proj:one-offs/02"},
		{epic: "running", oneOff: "claimed", want: "running proj:one-offs/03"},
		{epic: "paused", oneOff: "paused", want: "needs-you proj:one-offs/04"},
		{epic: "draft", oneOff: "draft", want: "needs-you proj:one-offs/05"},
		{epic: "done", stamps: stamped, want: "done proj:one-offs/90"},
		{epic: "done-then-cancelled", stamps: stamped + "evolve_skipped: true\n", oneOff: "cancelled", want: "done proj:one-offs/90"},
		{epic: "second-run", stamps: stamped, oneOff: "open", want: "queued proj:one-offs/08"},
		{epic: "skipped", stamps: "evolve_skipped: true\n", want: "skipped "},
		{epic: "never", want: "none"},
	}
	// Retros are off in this store, as in every store that does not enable them.
	h, base := rigs.StartEpicDetail(t, func(store string) {
		oneOffs := map[string]string{}
		for i, tc := range cases {
			rigs.WriteEpicFiles(t, store, tc.epic, retroLoop+tc.stamps+retroEnd, nil)
			if tc.oneOff == "" {
				continue
			}
			id := string([]byte{'0', byte('1' + i)})
			md := retroIssue(id, tc.oneOff, tc.epic)
			if tc.epic == "blocked" {
				md = rigs.IssueMD(id, tc.oneOff, "unique: "+oneoff.RetroKey("proj", tc.epic)+"\nblocked_by: [\"01\"]\n", "Retro")
			}
			oneOffs[id+"-retro.md"] = md
		}
		rigs.WriteEpicFiles(t, store, "one-offs", oneOffsMD, oneOffs)
	})
	for _, tc := range cases {
		code, d, body := rigs.GetEpicDetail(t, h, base, "proj:"+tc.epic)
		if code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", tc.epic, code, body)
		}
		if got := retroText(d.Retro); got != tc.want {
			t.Errorf("%s: retro = %q, want %q", tc.epic, got, tc.want)
		}
		if len(d.Slices) != 0 {
			t.Errorf("%s: a loop epic has slices %+v", tc.epic, d.Slices)
		}
	}
}

func TestEpicDetail_AMapCarriesItsImplementationEpicsRetro(t *testing.T) {
	t.Parallel()
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, "pair", retroMap+"evolve_skipped: true\n"+pairSlices+retroEnd, nil)
		rigs.WriteEpicFiles(t, store, "pair-impl", retroLoop+retroEnd, nil)
		rigs.WriteEpicFiles(t, store, "alone", retroMap+"evolve_ticket: proj:one-offs/90\n"+retroEnd, nil)
		rigs.WriteEpicFiles(t, store, "one-offs", oneOffsMD, map[string]string{"01-retro.md": retroIssue("01", "open", "pair-impl")})
	})
	for _, tc := range []struct{ address, own, impl string }{
		{"proj:pair", "skipped ", "queued proj:one-offs/01"},
		{"proj:alone", "done proj:one-offs/90", "none"},
	} {
		code, d, body := rigs.GetEpicDetail(t, h, base, tc.address)
		if code != http.StatusOK {
			t.Fatalf("%s: status %d: %s", tc.address, code, body)
		}
		if own, impl := retroText(d.Retro), retroText(firstSliceRetro(d)); own != tc.own || impl != tc.impl {
			t.Errorf("%s: retro = %q, impl_retro = %q, want %q and %q", tc.address, own, impl, tc.own, tc.impl)
		}
	}
}

func TestEpicDetail_ArchivedRetroUsesOnlyStampsForAReusedName(t *testing.T) {
	t.Parallel()
	const stamped = "evolve_ticket: proj:one-offs/90\n"
	h, base := rigs.StartEpicDetail(t, func(store string) {
		rigs.WriteEpicFiles(t, store, ".archive/gone", retroLoop+stamped+retroEnd, nil)
		rigs.WriteEpicFiles(t, store, ".archive/reused", retroLoop+stamped+retroEnd, nil)
		rigs.WriteEpicFiles(t, store, "reused", retroLoop+retroEnd, nil)
		// Only the implementation half's name is taken again.
		rigs.WriteEpicFiles(t, store, ".archive/pair", retroMap+pairSlices+retroEnd, nil)
		rigs.WriteEpicFiles(t, store, ".archive/pair-impl", retroLoop+"evolve_skipped: true\n"+retroEnd, nil)
		rigs.WriteEpicFiles(t, store, "pair-impl", retroLoop+retroEnd, nil)
		rigs.WriteEpicFiles(t, store, "one-offs", oneOffsMD, map[string]string{
			"01-retro.md": retroIssue("01", "open", "gone"),
			"02-retro.md": retroIssue("02", "open", "reused"),
			"03-retro.md": retroIssue("03", "open", "pair"),
			"04-retro.md": retroIssue("04", "open", "pair-impl"),
		})
	})
	for _, tc := range []struct{ address, own, impl string }{
		{"proj:gone", "queued proj:one-offs/01", "none"},
		{"proj:reused", "done proj:one-offs/90", "none"},
		{"proj:pair", "queued proj:one-offs/03", "skipped "},
	} {
		d := archivedDetail(t, h, base, tc.address)
		if own, impl := retroText(d.Retro), retroText(firstSliceRetro(d)); own != tc.own || impl != tc.impl {
			t.Errorf("%s: retro = %q, impl_retro = %q, want %q and %q", tc.address, own, impl, tc.own, tc.impl)
		}
	}
}

func TestEpicDetail_ARetroWaitingOnAPermissionPromptNeedsYou(t *testing.T) {
	t.Parallel()
	store := t.TempDir()
	rigs.WriteEpicFiles(t, store, "wanted", retroLoop+retroEnd, nil)
	rigs.WriteEpicFiles(t, store, "one-offs", oneOffsMD, map[string]string{"01-retro.md": retroIssue("01", "claimed", "wanted")})
	fake := servertest.NewHeadlessFake(nativerunner.VerdictLive)
	h := servertest.StartWithStore(t, store, servertest.WithRunner(fake), func(c *server.Config) { c.WebAddr = "127.0.0.1:0" })
	hs, err := h.Client.Handshake(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	retro := func() string {
		t.Helper()
		code, d, body := rigs.GetEpicDetail(t, h, hs.WebURL, "proj:wanted")
		if code != http.StatusOK {
			t.Fatalf("status %d: %s", code, body)
		}
		return retroText(d.Retro)
	}
	label, _, _ := worktree.IterationIdentity("one-offs", "01", "")
	if _, err := fake.Start(agentrunner.StartOptions{Label: label, Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	fake.SetState(label, agentrunner.StateWorking, "")
	if got, want := retro(), "running proj:one-offs/01"; got != want {
		t.Errorf("working agent: retro = %q, want %q", got, want)
	}
	fake.SetPending(label, &agentrunner.Pending{ID: "r1", Tool: "Bash", Input: []byte(`{"command":"ls"}`)})
	if got, want := retro(), "needs-you proj:one-offs/01"; got != want {
		t.Errorf("permission prompt: retro = %q, want %q", got, want)
	}
}
