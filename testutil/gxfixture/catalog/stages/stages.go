// Package stages is the fixture scenarios of the Create PR stages of the pr-flow
// epic. Package catalog registers them; they live here because it is full.
package stages

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/server/prflow"
	"github.com/elentok/gx/testutil/ghfake"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// PushHoldFile, in the bare origin, holds every push of the pr-flow epic branch
// until it is removed.
const PushHoldFile = "gx-push-hold"

// Scenarios are the stage scenarios, by name.
var Scenarios = map[string]spec.Scenario{}

// waitClaimed polls until the ticket's agent has claimed it.
func waitClaimed(env output.PostStartEnv, addr string) error {
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		out, err := env.Gx(env.Repo, "tickets", "show", addr)
		if err == nil && strings.Contains(string(out), "status: claimed") {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return fmt.Errorf("%s was not claimed in time", addr)
}

// The helpers below seed the PR text stages of the pr-flow epic, which is
// Epics[0], with the server's own writers.

func stageAddr(sc spec.Scenario) string { return sc.Epics[0].Project + ":" + sc.Epics[0].Name }

func stageDir(env output.PostStartEnv, sc spec.Scenario) string {
	return filepath.Join(env.Store, sc.Epics[0].Project, sc.Epics[0].Name)
}

// queueVerb runs `gx server queue <verb>` on the epic, retrying while the
// server's index has not yet seen a ticket just written.
func queueVerb(env output.PostStartEnv, sc spec.Scenario, verb string) error {
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		out, err := env.Gx(env.Repo, "server", "queue", verb, stageAddr(sc))
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("queue %s: %w\n%s", verb, err, out)
		}
	}
}

// startPRText writes a pr-text ticket and returns its path.
func startPRText(env output.PostStartEnv, sc spec.Scenario) (string, error) {
	dir := stageDir(env, sc)
	id, _, err := prflow.StartPRText(dir, prflow.TextJob{
		Epic:     stageAddr(sc),
		Worktree: filepath.Join(filepath.Dir(env.Repo), sc.Epics[0].Name),
	})
	if err != nil {
		return "", err
	}
	return prTextPath(dir, id)
}

func prTextPath(dir, id string) (string, error) {
	all := tickets.LoadEpicAt(dir).Tickets
	i := slices.IndexFunc(all, func(t tickets.Ticket) bool { return filepath.Base(t.Path) == id+"-pr-text.md" })
	if i < 0 {
		return "", fmt.Errorf("no pr-text ticket %s in %s", id, dir)
	}
	return all[i].Path, nil
}

// finishPRText leaves the epic with a finished, valid PR text.
func finishPRText(env output.PostStartEnv, sc spec.Scenario) error {
	path, err := startPRText(env, sc)
	if err != nil {
		return err
	}
	return FinishTicket(path)
}

// FinishTicket marks the pr-text ticket at path done with a valid text.
func FinishTicket(path string) error {
	err := schema.UpdateTicketWithBody(path, func(t *schema.Ticket, body *string) {
		t.Status, t.BlockedBy = schema.StatusDone, nil
		*body = schema.SetSection(*body, "Resolution", "Title: Add ticket search\n\nBody:\nSearch tickets by title and body.")
	})
	if err != nil {
		return err
	}
	reason, err := prflow.CheckText(path)
	if err == nil && reason != "" {
		err = fmt.Errorf("seeded PR text is unusable: %s", reason)
	}
	return err
}

// withPostStart runs seed once the server is up.
func withPostStart(sc spec.Scenario, seed func(output.PostStartEnv, spec.Scenario) error) spec.Scenario {
	sc.PostStart = func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
		return nil, seed(env, sc)
	}
	return sc
}

// opening is a Slice with a finished PR text and no PR, whose push is held.
func opening() spec.Scenario {
	sc := WithPRDesign(spec.PRFlowAwaiting())
	sc.FakeGH.OriginSetup = func(_ spec.Git, repo string) error {
		bare := filepath.Join(filepath.Dir(repo), "origin", filepath.FromSlash(ghfake.Repo)+".git")
		hold := filepath.Join(bare, PushHoldFile)
		if err := os.WriteFile(hold, nil, 0o644); err != nil {
			return err
		}
		// An update hook, because InstallPushLog writes pre- and post-receive after
		// this. The loop is bounded so a killed fixture leaves no shell behind for good.
		hook := "#!/bin/sh\n[ \"$1\" = refs/heads/" + spec.PRFlowEpic + " ] || exit 0\n" +
			"n=0\nwhile [ -f '" + hold + "' ] && [ $n -lt 18000 ]; do sleep 0.2; n=$((n+1)); done\n"
		return os.WriteFile(filepath.Join(bare, "hooks", "update"), []byte(hook), 0o755)
	}
	return sc
}
