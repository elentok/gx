package promotetest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	store := t.TempDir()
	servertest.WriteTicket(t, store, "proj", "plain", "01", "first", "")
	f := promoteFixture{DesignsFixture: rigs.StartDesignsIn(t, store), project: filepath.Join(store, "proj")}
	f.mapDir = filepath.Join(f.project, "idea")
	res, err := f.H.Client.Sessions.OpenDesign(f.Ctx, wire.DesignOpenRequest{Epic: "idea", NewDesign: true, Idea: "idea", Project: "proj"})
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

// state is everything a refused or unbuilt promote must leave as it was.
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
	copies, err := promotecopy.List(f.project)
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

func TestPromoteThatPassesEveryCheckIsNotBuiltYet(t *testing.T) {
	f := startPromote(t)
	for name, commit := range map[string]bool{"committed.txt": true, "uncommitted.txt": false} {
		if err := os.WriteFile(filepath.Join(f.worktree, name), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if commit {
			servertest.GitOut(t, f.worktree, "add", name)
			servertest.GitOut(t, f.worktree, "commit", "-m", "design work")
		}
	}
	before := f.state(t)
	res, err := f.promote(t, "proj:idea", "what we found")
	if err == nil || !strings.Contains(err.Error(), "not built yet") {
		t.Errorf("promote = %+v, %v, want the not-built-yet error", res, err)
	}
	f.assertUnchanged(t, before)
}
