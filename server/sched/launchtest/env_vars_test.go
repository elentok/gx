package launchtest_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/servertest/rigs"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/agentfake"
)

// sessionNames are the names of the shell's own agent session; the server may
// carry them, no agent may.
var sessionNames = []string{"CLAUDECODE", "CLAUDE_CODE_ENTRYPOINT", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SESSION_ID", "CODEX_THREAD_ID"}

// firstLaunch waits for the first agent launch in the env log.
func firstLaunch(t *testing.T, h *servertest.Harness, envLog string) agentfake.EnvLaunch {
	t.Helper()
	var got agentfake.EnvLaunch
	if !servertest.Poll(30*time.Second, func() bool {
		ls, _ := agentfake.ReadEnvLaunches(envLog)
		if len(ls) == 0 {
			return false
		}
		got = ls[0]
		return true
	}) {
		t.Fatalf("no agent launch in the env log; server log:\n%s", h.LogTail(40))
	}
	return got
}

// Every queue agent gets the agent environment variables: the global list and
// the project's, the project winning, over the server's own env.
func TestEnvVarsReachQueueAgents(t *testing.T) {
	for _, harness := range []string{"claude", "codex"} {
		t.Run(harness, func(t *testing.T) {
			t.Parallel()
			store, repo := t.TempDir(), testutil.TempRepo(t)
			cache, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(t.TempDir(), "cache-link")
			if err := os.Symlink(cache, link); err != nil {
				t.Fatal(err)
			}
			envLog := filepath.Join(t.TempDir(), "env.log")
			servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
			if err := servertest.WriteProjectRepo(store, "proj", repo,
				`,"agents":{"env":["WHO=project","GOCACHE=`+link+`"]}`); err != nil {
				t.Fatal(err)
			}
			cfgPath := filepath.Join(t.TempDir(), "config.json")
			servertest.WriteConfig(t, cfgPath, store, map[string]any{"agents": map[string]any{"env": []string{
				"WHO=global", "ONLY_GLOBAL=g", "KEEP_SERVER=row", "PATH=${HOME}/extra:${PATH}",
				"A=${NOT_SET}x", "B=$HOME", "GX_AGENT=mine",
			}}})
			env := []string{agentfake.EnvLogEnv + "=" + envLog, "KEEP_SERVER=server"}
			for _, n := range sessionNames {
				env = append(env, n+"=server")
			}
			if harness == "codex" {
				env = append(env, "PATH="+servertest.FakeCodexDir(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
			}
			h := servertest.StartWithStore(t, store, servertest.WithEnv(env...), servertest.WithConfigFile(cfgPath))
			servertest.Reload(t, h)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			if res, err := h.Client.Queue.Add(ctx, "proj:epic-a/01", harness); err != nil || res.Refused {
				t.Fatalf("add: %+v, %v", res, err)
			}
			got := firstLaunch(t, h, envLog)
			if got.Harness != harness {
				t.Fatalf("harness = %q, want %q", got.Harness, harness)
			}
			for _, n := range sessionNames {
				if v, ok := got.Env[n]; ok {
					t.Errorf("agent env carries %s=%q", n, v)
				}
			}
			home := got.Env["HOME"]
			want := map[string]string{
				"WHO":         "project",
				"ONLY_GLOBAL": "g",
				"KEEP_SERVER": "row",
				"A":           "x",
				"B":           "$HOME",
				"GX_AGENT":    harness,
			}
			for k, v := range want {
				if got.Env[k] != v {
					t.Errorf("env %s = %q, want %q", k, got.Env[k], v)
				}
			}
			if !strings.HasPrefix(got.Env["PATH"], home+"/extra:") {
				t.Errorf("PATH = %q, want it to start with %q", got.Env["PATH"], home+"/extra:")
			}
			if !servertest.Poll(5*time.Second, func() bool { return strings.Contains(h.LogTail(200), "GX_AGENT=mine") }) {
				t.Errorf("server log has no line for the refused entry:\n%s", h.LogTail(40))
			}
			if n := strings.Count(h.LogTail(500), "GX_AGENT=mine"); n != 1 {
				t.Errorf("server log names the refused entry %d times, want 1", n)
			}
			if harness == "codex" && !strings.Contains(strings.Join(got.Args, "\n"), cache) {
				t.Errorf("codex args %q do not name the GOCACHE folder %q", got.Args, cache)
			}
		})
	}
}

// A Codex queue agent gets the shell-environment overrides when the setting is
// on for its project: the global value, or the project's own either way.
func TestCodexPassEnvReachesQueueAgents(t *testing.T) {
	for _, tc := range []struct {
		name, global, project string
		want                  bool
	}{
		{"unset", "", "", false},
		{"global on", `true`, "", true},
		{"global on, project off", `true`, `,"agents":{"codex-pass-env":false}`, false},
		{"global off, project on", `false`, `,"agents":{"codex-pass-env":true}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			store, repo := t.TempDir(), testutil.TempRepo(t)
			envLog := filepath.Join(t.TempDir(), "env.log")
			servertest.WriteTicket(t, store, "proj", "epic-a", "01", "first", "")
			if err := servertest.WriteProjectRepo(store, "proj", repo, tc.project); err != nil {
				t.Fatal(err)
			}
			agents := map[string]any{}
			if tc.global != "" {
				agents["codex-pass-env"] = tc.global == "true"
			}
			cfgPath := filepath.Join(t.TempDir(), "config.json")
			servertest.WriteConfig(t, cfgPath, store, map[string]any{"agents": agents})
			env := []string{agentfake.EnvLogEnv + "=" + envLog, "PATH=" + servertest.FakeCodexDir(t) + string(os.PathListSeparator) + os.Getenv("PATH")}
			h := servertest.StartWithStore(t, store, servertest.WithEnv(env...), servertest.WithConfigFile(cfgPath))
			servertest.Reload(t, h)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			if res, err := h.Client.Queue.Add(ctx, "proj:epic-a/01", "codex"); err != nil || res.Refused {
				t.Fatalf("add: %+v, %v", res, err)
			}
			got := firstLaunch(t, h, envLog)
			args := strings.Join(got.Args, "\n")
			for _, p := range []string{"inherit=all", "ignore_default_excludes=true", "exclude=[]", "include_only=[]"} {
				if has := strings.Contains(args, "shell_environment_policy."+p); has != tc.want {
					t.Errorf("args carry shell_environment_policy.%s = %v, want %v", p, has, tc.want)
				}
			}
		})
	}
}

// The merge-conflict agent gets the variables too, read when it starts: a
// change made while the queue agent ran reaches it.
// The fake codex takes no scripted turns, so only Claude runs the conflict here;
// the Codex roots are pinned in ralphloop's TestResolveCherryPickConflict_CodexLaunchGetsTheCodexRoots.
// Large: the conflict agent could start with stale or missing env, which needs a real cherry-pick clash and a real agent process that logs its env.
func TestEnvVarsReachTheConflictAgent(t *testing.T) {
	t.Parallel()
	harness := "claude"
	link := t.TempDir()
	envLog := filepath.Join(t.TempDir(), "env.log")
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	var store string
	writeGlobal := func(value string) {
		servertest.WriteConfig(t, cfgPath, store, map[string]any{"agents": map[string]any{"env": []string{
			"ONLY_GLOBAL=" + value, "WHO=global", "GOCACHE=" + link,
		}}})
	}
	env := []string{agentfake.EnvLogEnv + "=" + envLog}
	var resolved atomic.Bool
	f := servertest.NewSchedFixture(t, map[string]servertest.TicketOpts{"01": {Agent: harness}},
		func(f *servertest.SchedFixture, p *servertest.Turn, id string) {
			if p.Cwd == f.FeatureWorktree(t) {
				rigs.ResolveClash(t, p)
				resolved.Store(true)
				return
			}
			writeGlobal("new")
			servertest.Reload(t, f.H)
			rigs.CommitAndClash(t, f, p)
			rigs.ReportFinished(t, f, id)
		},
		func(c *server.Config) {
			store = c.TicketStore
			writeGlobal("old")
			servertest.WithEnv(env...)(c)
			servertest.WithConfigFile(cfgPath)(c)
		})
	if err := servertest.WriteProjectRepo(f.Store, "proj", f.Repo, `,"auto-ff-merge":true,"agents":{"env":["WHO=project"]}`); err != nil {
		t.Fatal(err)
	}
	servertest.Reload(t, f.H)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if res, err := f.H.Client.Queue.Add(ctx, "proj:"+servertest.SchedEpic+"/01", harness); err != nil || res.Refused {
		t.Fatalf("add: %+v, %v", res, err)
	}
	if !servertest.Poll(45*time.Second, resolved.Load) {
		t.Fatalf("resolver never took its turn; server log:\n%s", f.H.LogTail(40))
	}
	var got agentfake.EnvLaunch
	ls, _ := agentfake.ReadEnvLaunches(envLog)
	for _, l := range ls {
		if l.Cwd == f.FeatureWorktree(t) {
			got = l
		}
	}
	if got.Env["WHO"] != "project" || got.Env["ONLY_GLOBAL"] != "new" {
		t.Errorf("resolver env WHO=%q ONLY_GLOBAL=%q, want project and new; launches %+v", got.Env["WHO"], got.Env["ONLY_GLOBAL"], ls)
	}
}

// Interactive sessions get the variables too: a running one keeps its env, a
// resume reads the lists again, and a project with no list gets the global one.
func TestEnvVarsReachSessions(t *testing.T) {
	for _, harness := range []string{"claude", "codex"} {
		t.Run(harness, func(t *testing.T) {
			t.Parallel()
			store := t.TempDir()
			cache, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(t.TempDir(), "cache-link")
			if err := os.Symlink(cache, link); err != nil {
				t.Fatal(err)
			}
			envLog := filepath.Join(t.TempDir(), "env.log")
			home, codexHome := t.TempDir(), t.TempDir()
			dirs := map[string]string{}
			for project, extra := range map[string]string{
				"proj":  `,"agents":{"env":["WHO=project"]}`,
				"other": `,"agents":{"env":["WHO=other"]}`,
				"bare":  "",
			} {
				servertest.WriteTicket(t, store, project, "epic-a", "01", "first", "")
				dirs[project] = testutil.TempRepo(t)
				if err := servertest.WriteProjectRepo(store, project, dirs[project], extra); err != nil {
					t.Fatal(err)
				}
			}
			writeGlobal := func(cfgPath, value string) {
				servertest.WriteConfig(t, cfgPath, store, map[string]any{"agents": map[string]any{"env": []string{
					"ONLY_GLOBAL=" + value, "WHO=global", "GOCACHE=" + link,
				}}})
			}
			cfgPath := filepath.Join(t.TempDir(), "config.json")
			writeGlobal(cfgPath, "old")
			bin := servertest.FakeCodexDir(t)
			if harness == "claude" {
				bin = t.TempDir()
				script := "#!/bin/sh\nexport " + agentfake.TUIEnv + "=1\nexec '" + os.Args[0] + "' \"$@\"\n"
				if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			data := t.TempDir()
			h := servertest.StartWithStore(t, store, servertest.WithTestHolder(), servertest.WithConfigFile(cfgPath),
				servertest.WithEnv(agentfake.EnvLogEnv+"="+envLog, "HOME="+home, "XDG_DATA_HOME="+data, "CLAUDE_CONFIG_DIR="+filepath.Join(home, ".claude"),
					"CODEX_HOME="+codexHome, "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH")))
			servertest.Reload(t, h)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			create := func(project string) string {
				res, err := h.Client.Sessions.Create(ctx, wire.CreateSessionRequest{Project: project, Dir: dirs[project], Harness: harness})
				if err != nil || res.Session == nil {
					t.Fatalf("create %s: %+v, %v", project, res, err)
				}
				return res.Session.ID
			}
			launches := func(n int) []agentfake.EnvLaunch {
				var ls []agentfake.EnvLaunch
				if !servertest.Poll(30*time.Second, func() bool {
					ls, _ = agentfake.ReadEnvLaunches(envLog)
					return len(ls) >= n
				}) {
					t.Fatalf("want %d launches, got %d; server log:\n%s", n, len(ls), h.LogTail(40))
				}
				return ls
			}
			check := func(l agentfake.EnvLaunch, who, global string) {
				t.Helper()
				if l.Env["WHO"] != who || l.Env["ONLY_GLOBAL"] != global {
					t.Errorf("env WHO=%q ONLY_GLOBAL=%q, want %q and %q", l.Env["WHO"], l.Env["ONLY_GLOBAL"], who, global)
				}
				if harness == "codex" && !strings.Contains(strings.Join(l.Args, "\n"), cache) {
					t.Errorf("codex args %q do not name the GOCACHE folder %q", l.Args, cache)
				}
				docs := filepath.Join(data, "gx", "docs")
				if got := strings.Contains(strings.Join(l.Args, "\n"), docs); got != (harness == "codex") {
					t.Errorf("%s args %q name the docs folder %q = %v", harness, l.Args, docs, got)
				}
			}

			id := create("proj")
			check(launches(1)[0], "project", "old")
			create("bare")
			check(launches(2)[1], "global", "old")

			writeGlobal(cfgPath, "new")
			servertest.Reload(t, h)
			if ls, _ := agentfake.ReadEnvLaunches(envLog); len(ls) != 2 || ls[0].Env["ONLY_GLOBAL"] != "old" {
				t.Fatalf("a running session must keep its env; launches: %+v", ls)
			}
			if res, err := h.Client.Sessions.Stop(ctx, id); err != nil || res.Refused {
				t.Fatalf("stop: %+v, %v", res, err)
			}
			if harness == "codex" {
				conv, _ := servertest.ReadMeta(t, h, id)["conversation_id"].(string)
				rigs.WriteCodexRollout(t, codexHome, conv, dirs["proj"])
			} else {
				// Restore needs the transcript, which the fake claude does not write.
				conv, _ := servertest.ReadMeta(t, h, id)["conversation_id"].(string)
				testutil.WriteFile(t, home, ".claude/projects/p/"+conv+".jsonl", "{}\n")
			}
			if !servertest.Poll(30*time.Second, func() bool {
				res, err := h.Client.Sessions.Resume(ctx, id)
				return err == nil && !res.Refused
			}) {
				t.Fatalf("resume never accepted; server log:\n%s", h.LogTail(40))
			}
			check(launches(3)[2], "project", "new")
		})
	}
}
