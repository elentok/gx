package promotetest

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets/promotecopy"
)

// promoteFixture is an uncharted Design "idea" with a live session and a design
// worktree.
type promoteFixture struct {
	rigs.DesignsFixture
	project, mapDir, session, worktree string
}

func startPromote(t *testing.T) promoteFixture {
	t.Helper()
	return startPromoteWith(t, "idea", nil)
}

func startPromoteWith(t *testing.T, idea string, images []string, opts ...func(*server.Config)) promoteFixture {
	t.Helper()
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	f := promoteFixture{DesignsFixture: rigs.StartDesignsIn(t, store, opts...), project: filepath.Join(store, "proj")}
	f.mapDir = filepath.Join(f.project, "idea")
	// The start-up finishes every saved copy it finds. Ending late, it would take
	// the one a test leaves for the next start.
	<-f.H.Server.StartupDone()
	res, err := f.H.Client.Sessions.OpenDesign(f.Ctx, wire.DesignOpenRequest{Epic: "idea", NewDesign: true, Idea: idea, Project: "proj", ImagePaths: images})
	if err != nil || res.Refused || res.Session == nil {
		t.Fatalf("open = %+v, %v", res, err)
	}
	f.session = res.Session.ID
	f.worktree, _ = servertest.ReadMeta(t, f.H, f.session)["dir"].(string)
	return f
}

func (f promoteFixture) promote(t *testing.T, epic, findings string) (wire.SessionResult, error) {
	t.Helper()
	return f.H.Client.Sessions.PromoteDesign(f.Ctx, ops.DesignPromoteRequest{Epic: epic, Findings: findings})
}

// state is everything a refused promote must leave as it was.
func (f promoteFixture) state(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	ticket, err := os.ReadFile(filepath.Join(f.mapDir, "ticket.md"))
	if err != nil {
		t.Fatalf("map folder: %v", err)
	}
	b.Write(ticket)
	b.WriteString(servertest.GitOut(t, f.worktree, "log", "--format=%H"))
	b.WriteString(servertest.GitOut(t, f.worktree, "status", "--porcelain"))
	for _, s := range f.Live(t) {
		fmt.Fprintf(&b, "\nlive %s", s.ID)
	}
	return b.String()
}

func (f promoteFixture) assertUnchanged(t *testing.T, before string) {
	t.Helper()
	if after := f.state(t); after != before {
		t.Errorf("state changed:\n%s\nwant:\n%s", after, before)
	}
	assertNoCopy(t, f.project)
}

func assertNoCopy(t *testing.T, project string) {
	t.Helper()
	copies, err := promotecopy.List(project)
	if err != nil || len(copies) != 0 {
		t.Errorf("copies = %+v, %v, want none", copies, err)
	}
}

func appendTo(t *testing.T, path, text string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, text...), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestPromoteRefusals(t *testing.T) {
	cases := map[string]struct {
		arrange  func(t *testing.T, f promoteFixture)
		epic     string
		findings string
		reason   string
	}{
		"unknown project": {epic: "nope:idea", reason: wire.ReasonDesignUnknownEpic},
		"unknown epic":    {epic: "proj:nope", reason: wire.ReasonDesignUnknownEpic},
		"not a map":       {epic: "proj:plain", reason: wire.ReasonDesignNotMapEpic},
		"milestone map": {
			arrange: func(t *testing.T, f promoteFixture) {
				path := filepath.Join(f.mapDir, "ticket.md")
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				text := strings.Replace(string(data), "---\n", "---\ninitiative: big\n", 1)
				if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			},
			reason: ops.ReasonPromoteMilestone,
		},
		"destination": {
			arrange: func(t *testing.T, f promoteFixture) {
				appendTo(t, filepath.Join(f.mapDir, "ticket.md"), "\n## Destination\n\nthere\n")
			},
			reason: wire.ReasonDesignNotUncharted,
		},
		"ticket": {
			arrange: func(t *testing.T, f promoteFixture) {
				servertest.WriteTicket(t, filepath.Dir(f.project), "proj", "idea", "01", "first", "")
			},
			reason: wire.ReasonDesignNotUncharted,
		},
		"branch of the slug": {
			arrange: func(t *testing.T, f promoteFixture) { servertest.GitOut(t, f.Repo, "branch", "idea") },
			reason:  ops.ReasonPromoteNameTaken,
		},
		"design epic": {
			arrange: func(t *testing.T, f promoteFixture) {
				servertest.WriteTicket(t, filepath.Dir(f.project), "proj", "idea-design", "01", "first", "")
			},
			reason: ops.ReasonPromoteNameTaken,
		},
		"no findings": {findings: " \n\t", reason: wire.ReasonEmptyPrompt},
		"copy unwritable": {
			arrange: func(t *testing.T, f promoteFixture) {
				dir := filepath.Join(f.project, ".promotes")
				if err := os.Mkdir(dir, 0o500); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
			},
			reason: ops.ReasonPromoteCopyUnwritable,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := startPromote(t)
			if tc.arrange != nil {
				tc.arrange(t, f)
			}
			epic, findings := tc.epic, tc.findings
			if epic == "" {
				epic = "proj:idea"
			}
			if findings == "" {
				findings = "what we found"
			}
			before := f.state(t)
			res, err := f.promote(t, epic, findings)
			if err != nil || !res.Refused || res.Reason != tc.reason || res.Message == "" {
				t.Errorf("promote = %+v, %v, want refusal %s", res, err, tc.reason)
			}
			f.assertUnchanged(t, before)
		})
	}
}

// dirtyWorktree leaves the design worktree with a commit and an uncommitted
// file, both of which a promote discards.
func (f promoteFixture) dirtyWorktree(t *testing.T) {
	t.Helper()
	writeFile(t, filepath.Join(f.worktree, "committed.txt"), "x\n")
	servertest.GitOut(t, f.worktree, "add", "committed.txt")
	servertest.GitOut(t, f.worktree, "commit", "-m", "design work")
	writeFile(t, filepath.Join(f.worktree, "uncommitted.txt"), "x\n")
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// initiative is the epic's ticket.md once it is an Initiative, else "".
func (f promoteFixture) initiative() string {
	data, err := os.ReadFile(filepath.Join(f.mapDir, "ticket.md"))
	if err != nil || !strings.Contains(string(data), "kind: initiative\n") {
		return ""
	}
	return string(data)
}

func TestPromoteMakesAnInitiative(t *testing.T) {
	src := t.TempDir()
	images := []string{filepath.Join(src, "one.png"), filepath.Join(src, "two.png")}
	// The open sorts a source by its bytes: without the PNG signature it is a file.
	const pngMagic = "\x89PNG\r\n\x1a\n"
	for _, image := range images {
		writeFile(t, image, pngMagic+"bytes of "+filepath.Base(image))
	}
	// The idea's own headings are demoted when the map is written, so text under
	// them does not read as charted.
	f := startPromoteWith(t, "the idea\n\n## Destination\n\nsome place\n\n## Goal\n\na goal", images)
	writeFile(t, filepath.Join(f.mapDir, "images", "unlisted.png"), pngMagic+"bytes of unlisted.png")
	f.dirtyWorktree(t)

	res, err := f.promote(t, "proj:idea", "what we found")
	if err != nil || res.Refused || !res.EpicCreated {
		t.Fatalf("promote = %+v, %v, want a created epic", res, err)
	}

	text := f.initiative()
	for _, want := range []string{"the idea", "### Destination", "### Goal", "a goal", "what we found"} {
		if !strings.Contains(text, want) {
			t.Errorf("Initiative lacks %q:\n%s", want, text)
		}
	}
	if n := strings.Count(text, "\n## Initial prompt\n"); n != 1 {
		t.Errorf("Initial prompt sections = %d, want 1:\n%s", n, text)
	}
	for _, unwanted := range []string{"design_", "\n## Destination", "\n## Goal", "\n### Initial prompt\n"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("Initiative holds %q:\n%s", unwanted, text)
		}
	}
	for _, name := range []string{"one.png", "two.png", "unlisted.png"} {
		got, err := os.ReadFile(filepath.Join(f.mapDir, "images", name))
		if err != nil || string(got) != pngMagic+"bytes of "+name {
			t.Errorf("image %s = %q, %v", name, got, err)
		}
	}
	if got := servertest.GitOut(t, f.Repo, "branch", "--list", "idea-design"); got != "" {
		t.Errorf("design branch stays: %q", got)
	}
	if _, err := os.Stat(f.worktree); !os.IsNotExist(err) {
		t.Errorf("worktree stat = %v, want gone", err)
	}
	if meta := servertest.ReadMeta(t, f.H, f.session); meta["no_resume"] != true {
		t.Errorf("session meta = %v, want a no-resume stop", meta)
	}
	if live := f.Live(t); len(live) != 1 || res.Session == nil || live[0].ID != res.Session.ID || live[0].ID == f.session {
		t.Errorf("live sessions = %+v, want only the Initiative's %+v", live, res.Session)
	}
	assertNoCopy(t, f.project)
}

func TestPromoteThatCannotDeleteLeavesTheDesign(t *testing.T) {
	f := startPromote(t)
	// git worktree remove -f refuses a locked worktree.
	servertest.GitOut(t, f.Repo, "worktree", "lock", f.worktree)

	res, err := f.promote(t, "proj:idea", "what we found")
	if err == nil || !strings.Contains(err.Error(), "locked") || res.Refused {
		t.Errorf("promote = %+v, %v, want the removal error", res, err)
	}
	for _, path := range []string{filepath.Join(f.mapDir, "ticket.md"), f.worktree} {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("Design lost: %v", err)
		}
	}
	if got := servertest.GitOut(t, f.Repo, "branch", "--list", "idea-design"); got == "" {
		t.Error("design branch is gone")
	}
	assertNoCopy(t, f.project)
}

func TestPromoteFinishesWhenTheCallerGoesAway(t *testing.T) {
	f := startPromote(t)
	ctx, cancel := context.WithCancel(f.Ctx)
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		// The caller goes away, so its answer says nothing.
		_, _ = f.H.Client.Sessions.PromoteDesign(ctx, ops.DesignPromoteRequest{Epic: "proj:idea", Findings: "what we found"})
	}()
	designStopped := func() bool {
		return !slices.ContainsFunc(f.Live(t), func(s wire.SessionInfo) bool { return s.ID == f.session })
	}
	servertest.WaitFor(t, 10*time.Second, "the design session to stop", designStopped)
	cancel()
	<-done
	servertest.WaitFor(t, 10*time.Second, "the Initiative", func() bool { return f.initiative() != "" })
	servertest.WaitFor(t, 10*time.Second, "the Initiative's session", func() bool { return designStopped() && len(f.Live(t)) == 1 })
}
