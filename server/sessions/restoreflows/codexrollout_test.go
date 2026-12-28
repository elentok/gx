package restoreflows_test

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/agentfake/codex"
)

// fakeCodexOpts runs the server's Codex sessions on the fake, with home as
// Codex's home.
func fakeCodexOpts(t *testing.T, home string) func(*server.Config) {
	t.Helper()
	return servertest.WithEnv(
		"PATH="+servertest.FakeCodexDir(t)+string(os.PathListSeparator)+os.Getenv("PATH"),
		"CODEX_HOME="+home,
	)
}

// stoppedCodexChat is an Exited Codex plain chat in a registered project.
func stoppedCodexChat(t *testing.T, opts ...func(*server.Config)) (h *servertest.Harness, ctx context.Context, home, id, conv, dir string) {
	t.Helper()
	home = t.TempDir()
	h, ctx, id, conv, dir = stoppedCodexSession(t, append(opts, fakeCodexOpts(t, home))...)
	registerProj(t, h)
	return h, ctx, home, id, conv, dir
}

func rolloutName(conv string) string { return "rollout-2026-10-30T00-00-00-" + conv + ".jsonl" }

func activeRollout(conv string) string { return "sessions/2026/10/30/" + rolloutName(conv) }

func archivedRollout(conv string) string { return "archived_sessions/" + rolloutName(conv) }

// placeRollout writes conv's rollout, as of a session in dir, at rel under home.
func placeRollout(t *testing.T, home, conv, dir, rel string) {
	t.Helper()
	writeCodexRollout(t, home, conv, dir)
	path := filepath.Join(home, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(home, activeRollout(conv)), path); err != nil {
		t.Fatal(err)
	}
}

// rollouts lists the rollout files under home, relative to it.
func rollouts(t *testing.T, home string) []string {
	t.Helper()
	var found []string
	err := fs.WalkDir(os.DirFS(home), ".", func(path string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() && strings.HasPrefix(e.Name(), "rollout-") {
			found = append(found, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func failUnarchive(t *testing.T, home, text string) {
	t.Helper()
	path := codex.CodexUnarchiveErrorPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func isIdle(s wire.SessionInfo) bool { return s.Status.State == wire.SessionIdle }

func TestResumeSession_CodexRolloutStates(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		state string
		// at and want are the rollout's place before and after, "" for none.
		at, want func(conv string) string
		// elsewhere records the rollout as made in another folder.
		elsewhere bool
	}{
		{state: "compressed", at: zst(activeRollout), want: zst(activeRollout)},
		{state: "archived", at: archivedRollout, want: activeRollout},
		{state: "archived and compressed", at: zst(archivedRollout), want: zst(activeRollout)},
		{state: "plain from another folder", at: activeRollout, want: activeRollout, elsewhere: true},
		{state: "no rollout"},
	} {
		t.Run(tc.state, func(t *testing.T) {
			t.Parallel()
			h, ctx, home, id, conv, dir := stoppedCodexChat(t)
			var want []string
			if tc.at != nil {
				if tc.elsewhere {
					dir = t.TempDir()
				}
				placeRollout(t, home, conv, dir, tc.at(conv))
				want = []string{tc.want(conv)}
				// A rollout outside the archive must not be unarchived.
				if !strings.HasPrefix(tc.at(conv), "archived_sessions/") {
					failUnarchive(t, home, "unarchive ran")
				}
			}

			res, err := h.Client.Sessions.Resume(ctx, id)

			if tc.at == nil {
				if err != nil || res.Reason != wire.ReasonSessionNoResume || !strings.Contains(res.Message, "rollout") {
					t.Fatalf("resume = %+v, %v; want refused %s", res, err, wire.ReasonSessionNoResume)
				}
			} else {
				if err != nil || res.Refused {
					t.Fatalf("resume = %+v, %v", res, err)
				}
				waitForSnapshot(ctx, t, h, id, isIdle)
			}
			if got := rollouts(t, home); !slices.Equal(got, want) {
				t.Errorf("rollouts = %q, want %q", got, want)
			}
		})
	}
}

// zst is at's rollout once Codex compressed it.
func zst(at func(string) string) func(string) string {
	return func(conv string) string { return at(conv) + ".zst" }
}

func TestResumeSession_CodexUnarchiveFailureRefuses(t *testing.T) {
	t.Parallel()
	h, ctx, home, id, conv, dir := stoppedCodexChat(t)
	placeRollout(t, home, conv, dir, archivedRollout(conv))
	failUnarchive(t, home, "the disk is full")

	res, err := h.Client.Sessions.Resume(ctx, id)

	if err != nil || res.Reason != wire.ReasonSessionUnarchiveFailed || !strings.Contains(res.Message, "the disk is full") {
		t.Fatalf("resume = %+v, %v; want refused with Codex's error", res, err)
	}
	waitForSnapshot(ctx, t, h, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	if run := readMeta(t, h, id)["run"]; run != nil {
		t.Errorf("run = %v, want no launch", run)
	}
}

func TestResumeSession_CodexRetriesAfterALaunchThatFailed(t *testing.T) {
	t.Parallel()
	models, err := json.Marshal(agentfake.ProbeConfig{Models: []agentfake.ProbeModel{{Value: "gone", Behaviour: agentfake.ModelExitAtStart}}})
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(t.TempDir(), "models.json")
	if err := os.WriteFile(config, models, 0o644); err != nil {
		t.Fatal(err)
	}
	h, ctx, home, id, conv, dir := stoppedCodexChat(t, servertest.WithEnv(agentfake.CommandsFileEnv+"="+config))
	placeRollout(t, home, conv, dir, archivedRollout(conv))

	res, err := h.Client.Sessions.ResumeOnModel(ctx, wire.SessionResumeRequest{ID: id, Model: "gone"})
	if err != nil || res.Refused {
		t.Fatalf("resume on the failing model = %+v, %v", res, err)
	}
	waitForSnapshot(ctx, t, h, id, func(s wire.SessionInfo) bool { return s.Status.State == wire.SessionExited })
	if got, want := rollouts(t, home), []string{activeRollout(conv)}; !slices.Equal(got, want) {
		t.Fatalf("rollouts after the failed launch = %q, want %q", got, want)
	}

	res, err = h.Client.Sessions.ResumeOnModel(ctx, wire.SessionResumeRequest{ID: id, Model: "works"})
	if err != nil || res.Refused {
		t.Fatalf("retry = %+v, %v", res, err)
	}
	waitForSnapshot(ctx, t, h, id, isIdle)
}

func TestResumeSession_CodexUnarchivesAChatWhoseFolderIsGone(t *testing.T) {
	t.Parallel()
	h, ctx, home, id, conv, dir := stoppedCodexChat(t)
	repo := testutil.TempRepo(t)
	servertest.SetProjectRepoNoAutoMerge(t, h.TicketStore, "proj", repo)
	placeRollout(t, home, conv, dir, archivedRollout(conv))
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}

	res, err := h.Client.Sessions.ResumeOnModel(ctx, wire.SessionResumeRequest{ID: id, Dir: repo})

	if err != nil || res.Refused {
		t.Fatalf("restore = %+v, %v", res, err)
	}
	waitForSnapshot(ctx, t, h, id, isIdle)
	if got, want := rollouts(t, home), []string{activeRollout(conv)}; !slices.Equal(got, want) {
		t.Errorf("rollouts = %q, want %q", got, want)
	}
}

// A removed chat gets its new session only once the unarchive worked.
func TestResumeSession_CodexUnarchivesARemovedChat(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	h, ctx, evs, id, conv := startFakeSessionWith(t, wire.CreateSessionRequest{}, fakeCodexOpts(t, home))
	registerProj(t, h)
	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	report(t, conv, agentfake.Control{State: "done"})
	waitForSnapshot(ctx, t, h, id, isIdle)
	editMeta(t, h, id, map[string]any{"harness": "codex", "model": ""})
	stopFakeSession(ctx, t, h, evs, id)
	removeChat(ctx, t, h, id)
	placeRollout(t, home, conv, t.TempDir(), archivedRollout(conv))
	failUnarchive(t, home, "the disk is full")

	res, err := h.Client.Sessions.Resume(ctx, conv)

	if err != nil || !strings.Contains(res.Message, "the disk is full") {
		t.Fatalf("restore = %+v, %v; want refused with Codex's error", res, err)
	}
	if entries, err := os.ReadDir(h.SessionsDir); err != nil || len(entries) != 0 {
		t.Errorf("session dirs after the refusal = %v, %v; want none", entries, err)
	}

	if err := os.Remove(codex.CodexUnarchiveErrorPath(home)); err != nil {
		t.Fatal(err)
	}
	newID := restoreRemoved(ctx, t, h, wire.SessionResumeRequest{ID: conv})
	waitForSnapshot(ctx, t, h, newID, isIdle)
	if got, want := rollouts(t, home), []string{activeRollout(conv)}; !slices.Equal(got, want) {
		t.Errorf("rollouts = %q, want %q", got, want)
	}
}

func TestRestart_NeverUnarchivesACodexRollout(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	h, ctx, _, id, conv := startFakeSessionWith(t, wire.CreateSessionRequest{}, fakeCodexOpts(t, home), resumeOnStart)
	waitForHolder(t, filepath.Join(h.SessionsDir, id))
	report(t, conv, agentfake.Control{State: "done"})
	waitForSnapshot(ctx, t, h, id, isIdle)
	dir, _ := readMeta(t, h, id)["dir"].(string)
	killWhileDown(t, h, id)
	editMeta(t, h, id, map[string]any{"harness": "codex", "model": ""})
	placeRollout(t, home, conv, dir, archivedRollout(conv))

	h.Restart(t)

	got := waitForSnapshot(ctx, t, h, id, func(s wire.SessionInfo) bool { return s.Status.State != wire.SessionIdle })
	if got.Status.State != wire.SessionExited || got.Exit != wire.SessionExitCrashed {
		t.Errorf("session = %+v, want Exited crashed", got)
	}
	if got, want := rollouts(t, home), []string{archivedRollout(conv)}; !slices.Equal(got, want) {
		t.Errorf("rollouts = %q, want %q", got, want)
	}
}
