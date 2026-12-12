package limitsflows

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/tokenledger"
)

func (r *running) codexHome() string { return filepath.Join(r.Home(), ".codex") }

// rolloutRoots maps the cwd of every rollout the fake codex wrote (not the
// seeded ones) to its thread id.
func rolloutRoots(t *testing.T, r *running) map[string]string {
	t.Helper()
	seeded := map[string]bool{}
	for _, ro := range limitseed.CodexSeed(time.Now()).Rollouts {
		seeded[ro.ID] = true
	}
	out := map[string]string{}
	_ = filepath.WalkDir(filepath.Join(r.codexHome(), "sessions"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasPrefix(d.Name(), "rollout-") || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return nil
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(nil, 1<<20)
		if !sc.Scan() {
			return nil
		}
		var line struct {
			Type    string `json:"type"`
			Payload struct {
				ID  string `json:"id"`
				Cwd string `json:"cwd"`
			} `json:"payload"`
		}
		if json.Unmarshal(sc.Bytes(), &line) != nil || line.Type != "session_meta" || seeded[line.Payload.ID] {
			return nil
		}
		cwd, err := filepath.EvalSymlinks(line.Payload.Cwd)
		if err != nil {
			cwd = line.Payload.Cwd
		}
		out[cwd] = line.Payload.ID
		return nil
	})
	return out
}

// liveRoots returns the thread ids of the chat and the Queue agent.
func liveRoots(t *testing.T, r *running) (chat, queue string) {
	t.Helper()
	waitUntil(t, "both live codex rollouts", func() bool {
		var sessions []wire.SessionInfo
		if err := json.Unmarshal([]byte(r.Gx(t, "agents", "list", "--json")), &sessions); err != nil {
			return false
		}
		roots := rolloutRoots(t, r)
		chat, queue = "", ""
		for _, si := range sessions {
			dir, err := filepath.EvalSymlinks(si.Dir)
			if err != nil {
				dir = si.Dir
			}
			if id := roots[dir]; id != "" {
				if si.Queue {
					queue = id
				} else {
					chat = id
				}
			}
		}
		return chat != "" && queue != ""
	})
	return chat, queue
}

// codexRunning starts the Codex scenario and waits for the fill and both roots.
func codexRunning(t *testing.T) (r *running, chat, queue string) {
	t.Helper()
	r = startWith(t, "spend-page-codex", nil)
	r.waitMigrated(t)
	chat, queue = liveRoots(t, r)
	return r, chat, queue
}

func waitGroup(t *testing.T, r *running, root, want string) {
	t.Helper()
	waitUntil(t, "root "+root+" in group "+want, func() bool {
		g, _, ok, err := spendDB(t, r).RootGroup(root)
		return err == nil && ok && g == want
	})
}

// waitChildGroup waits for the child's own record (id "<child id>#<total>"; a
// root's records never satisfy it) and asserts its group is want.
func waitChildGroup(t *testing.T, r *running, child limitseed.CodexRollout, want string) {
	t.Helper()
	var total int64
	for _, q := range child.Requests {
		total += q.Input + q.Output
	}
	id := fmt.Sprintf("%s#%d", child.ID, total)
	var got string
	waitUntil(t, "record "+id+" in group "+want, func() bool {
		rec, ok, err := spendDB(t, r).Get(id)
		got = rec.Group
		return err == nil && ok && rec.Group == want
	})
	if got != want {
		t.Errorf("child record %s group = %q, want %q", id, got, want)
	}
}

func (r *running) writeRollout(t *testing.T, ro limitseed.CodexRollout) {
	t.Helper()
	if err := (&limitseed.CodexUsage{Rollouts: []limitseed.CodexRollout{ro}}).Seed(r.codexHome()); err != nil {
		t.Fatal(err)
	}
}

func rolloutOf(id, cwd, parent string, start time.Time) limitseed.CodexRollout {
	return limitseed.CodexRollout{ID: id, Cwd: cwd, Model: "gpt-5.1-codex", Start: start, Parent: parent,
		Requests: []limitseed.CodexRequest{{After: time.Minute, Input: 1_000, Output: 100}}}
}

func TestSpendPageCodex_ChatAndQueueSubagentGroups(t *testing.T) {
	r, chat, queue := codexRunning(t)
	defer r.Stop(t)
	// The fake codex's own requests are the chat and Queue roots' records.
	waitGroup(t, r, chat, tokenledger.GroupChat)

	child := rolloutOf("00000000-0000-4000-8000-0000000000c1", "/work/sub", queue, time.Now().Add(-time.Minute))
	r.writeRollout(t, child)
	waitChildGroup(t, r, child, tokenledger.GroupQueue)
}

func TestSpendPageCodex_EarlyRolloutIsOtherThenMoves(t *testing.T) {
	r, _, _ := codexRunning(t)
	defer r.Stop(t)
	// A root no gx session names reads Other and stays there.
	early := rolloutOf("00000000-0000-4000-8000-0000000000e1", "/work/early", "", time.Now().Add(-time.Minute))
	r.writeRollout(t, early)
	waitGroup(t, r, early.ID, tokenledger.GroupOther)
	// The move needs a gx session that starts this thread id; the fake codex
	// cannot take a chosen id (see Spec deviations), so the move is tested at
	// package level.
}

func TestSpendPageCodex_SecondPassChangesNothing(t *testing.T) {
	r, chat, queue := codexRunning(t)
	defer r.Stop(t)
	waitGroup(t, r, chat, tokenledger.GroupChat)
	sub := rolloutOf("00000000-0000-4000-8000-0000000000c2", "/work/sub", queue, time.Now().Add(-time.Minute))
	r.writeRollout(t, sub)
	waitChildGroup(t, r, sub, tokenledger.GroupQueue)
	db := spendDB(t, r)
	snap := func() (int, []string, map[string]spendstore.FileProgress) {
		var groups []string
		for _, id := range []string{chat, queue} {
			g, _, _, _ := db.RootGroup(id)
			groups = append(groups, g)
		}
		cps := map[string]spendstore.FileProgress{}
		_ = filepath.WalkDir(r.codexHome(), func(p string, d fs.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				if fp, ok, _ := db.Progress(p); ok {
					cps[p] = fp
				}
			}
			return nil
		})
		return recordCount(t, r), groups, cps
	}
	n, groups, cps := snap()
	// A new rollout's checkpoint proves a whole poll ran after the snapshot.
	probe := rolloutOf("00000000-0000-4000-8000-0000000000c3", "/work/sub", queue, time.Now().Add(-time.Minute))
	r.writeRollout(t, probe)
	waitUntil(t, "a later poll", func() bool {
		_, ok, err := db.Progress(probe.Path(r.codexHome()))
		return err == nil && ok
	})
	n2, groups2, cps2 := snap()
	if n2 != n+len(probe.Requests) || !slices.Equal(groups, groups2) {
		t.Errorf("second pass changed the store: %d/%v then %d/%v", n, groups, n2, groups2)
	}
	for p, was := range cps {
		if cps2[p] != was {
			t.Errorf("%s checkpoint %+v, was %+v", p, cps2[p], was)
		}
	}
}

func TestSpendPageCodex_AgentGroupShowsChatNotInteractive(t *testing.T) {
	r := fillRunning(t)
	defer r.Stop(t)
	s := r.stats(t, "--range", "30")
	var groups []string
	for _, d := range s.ClaudeUsage.Days {
		for _, g := range d.Groups {
			groups = append(groups, g.Group)
		}
	}
	if !slices.Contains(groups, tokenledger.GroupChat) {
		t.Errorf("agent groups %v have no Chat", groups)
	}
	if slices.Contains(groups, "Interactive") {
		t.Errorf("agent groups %v still have Interactive", groups)
	}
}
