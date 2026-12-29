package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/closedchatsseed"
	"github.com/elentok/gx/testutil/gxfixture/coreseed"
	"github.com/elentok/gx/testutil/gxfixture/historyseed"
	"github.com/elentok/gx/testutil/gxfixture/imageseed"
	"github.com/elentok/gx/testutil/gxfixture/presentationsseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/storeseed"
)

// seed writes the scenario's project repo (carrying the fake worker's config,
// which the worktrees inherit) and its tickets.
func (f *fixture) seed(sc scenario, now time.Time) error {
	repo := filepath.Join(f.root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		return err
	}
	cfg, err := json.Marshal(coreseed.WorkerConfig(sc, f.root, f.gx, f.cliEnv, f.hold, now))
	if err != nil {
		return err
	}
	// ownRepo makes a project's own repo; with the chat knob it carries the
	// worker config too, since a session reads the config from its dir.
	ownRepos := map[string]string{}
	ownRepo := func(p string) (string, error) {
		dir := filepath.Join(f.root, p+"-repo")
		if _, made := ownRepos[p]; made {
			return dir, nil
		}
		ownRepos[p] = dir
		if err := f.initRepo(dir); err != nil {
			return "", err
		}
		commitConfig := func() error {
			if err := os.WriteFile(filepath.Join(dir, agentfake.WorkerConfigFile), cfg, 0o644); err != nil {
				return err
			}
			for _, args := range [][]string{{"add", agentfake.WorkerConfigFile}, {"commit", "-m", "worker config"}} {
				if err := f.git(dir, args...); err != nil {
					return err
				}
			}
			return nil
		}
		if slices.Contains(sc.AgentRepos, p) {
			if err := commitConfig(); err != nil {
				return "", err
			}
		}
		if setup := sc.OwnGitSetup[p]; setup != nil {
			if err := setup(f.git, dir); err != nil {
				return "", err
			}
		}
		if sc.Chat {
			return dir, os.WriteFile(filepath.Join(dir, agentfake.WorkerConfigFile), cfg, 0o644)
		}
		if sc.Judge != nil && sc.Judge.Text != nil {
			// A judge runs in a worktree of the repo, which only sees what is committed.
			return dir, commitConfig()
		}
		return dir, nil
	}
	if err := os.WriteFile(filepath.Join(repo, agentfake.WorkerConfigFile), cfg, 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"init", "-b", "main"}, {"add", "."}, {"commit", "-m", "fixture"}} {
		if err := f.git(repo, args...); err != nil {
			return err
		}
	}
	if sc.GitSetup != nil {
		if err := sc.GitSetup(f.git, repo); err != nil {
			return err
		}
	}
	if sc.FakeGH != nil {
		if err := f.gh().AddOrigin(repo, sc.FakeGH); err != nil {
			return err
		}
	}
	if err := imageseed.Drafts(f.stateD, sc.Drafts); err != nil {
		return err
	}
	if err := presentationsseed.Seed(f.env, sc, now); err != nil {
		return err
	}
	if err := historyseed.Seed(f.stateD, sc.History, imageseed.PNGBase64); err != nil {
		return err
	}
	if sc.Conversations != nil {
		dir := filepath.Join(f.root, "data", "gx", "conversations")
		started, recs := sc.Conversations(now)
		if err := conversations.MarkStarted(dir, started); err != nil {
			return err
		}
		for _, r := range recs {
			if err := conversations.Save(dir, r); err != nil {
				return err
			}
		}
	}
	if err := closedchatsseed.Seed(f.root, spec.RootToken, now, sc.RemovedChats); err != nil {
		return err
	}
	for _, p := range sc.Projects {
		if err := servertest.WriteEpic(f.store, p, ""); err != nil {
			return err
		}
		if !sc.NoCheckConfig {
			body := `{"name":"` + p + `","checks":{}}`
			if err := os.WriteFile(filepath.Join(f.store, p, "project.json"), []byte(body), 0o644); err != nil {
				return err
			}
		}
		if slices.Contains(sc.PlainFolders, p) {
			dir := filepath.Join(f.root, p+"-folder")
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(dir, agentfake.WorkerConfigFile), cfg, 0o644); err != nil {
				return err
			}
			if err := servertest.WriteProjectRepo(f.store, p, dir, `,"vcs":"none"`); err != nil {
				return err
			}
		}
		if slices.Contains(sc.OwnRepos, p) {
			dir, err := ownRepo(p)
			if err != nil {
				return err
			}
			extra := ""
			if !sc.NoCheckConfig {
				extra = `,"checks":{}`
			}
			if err := servertest.WriteProjectRepo(f.store, p, dir, extra); err != nil {
				return err
			}
		}
	}
	for _, e := range sc.Epics {
		if err := servertest.WriteEpic(f.store, e.Project, e.Name); err != nil {
			return err
		}
		addr := e.Project + ":" + e.Name
		_, isMap := sc.DesignSteps[addr]
		if isMap {
			ticketMD := filepath.Join(f.store, e.Project, e.Name, "ticket.md")
			if err := os.WriteFile(ticketMD, []byte("---\nstatus: open\nkind: map\n---\n"), 0o644); err != nil {
				return err
			}
		}
		meta, hasMeta := sc.EpicMeta[addr]
		if body, hasBody := sc.EpicBody[addr]; hasMeta || hasBody {
			ticketMD := filepath.Join(f.store, e.Project, e.Name, "ticket.md")
			if err := coreseed.WriteEpicMD(f.root, ticketMD, meta, body); err != nil {
				return err
			}
		}
		if err := imageseed.EpicImages(filepath.Join(f.store, e.Project, e.Name, "images"), sc.EpicImages[addr]); err != nil {
			return err
		}
		if kind, ok := sc.Recovered[addr]; ok {
			ev := runlog.Event{Time: now, Type: string(events.RecoveryApplied), Kind: kind, Reason: "seeded", Outcome: "ok"}
			if err := runlog.AppendEvent(filepath.Join(f.store, e.Project), e.Name, ev); err != nil {
				return err
			}
		}
		if slices.Contains(sc.PickedEpics, addr) {
			ev := runlog.Event{Time: now, Type: string(events.CherryPicked)}
			if err := runlog.AppendEvent(filepath.Join(f.store, e.Project), e.Name, ev); err != nil {
				return err
			}
		}
		if err := storeseed.AppendRawRunLog(filepath.Join(f.store, e.Project, e.Name, "run-log.jsonl"), sc.RunLog[addr]); err != nil {
			return err
		}
		if err := coreseed.EpicTickets(f.store, sc, addr, e); err != nil {
			return err
		}
		extra := sc.ProjectExtra[e.Project]
		if sc.DiskLow {
			argv, err := json.Marshal([]string{cleanScript(f.diskDir())})
			if err != nil {
				return err
			}
			extra += `,"disk-space":{"cleanup-command":` + string(argv) + `}`
		}
		if !slices.Contains(sc.ManualMerge, e.Project) {
			extra += `,"auto-ff-merge":true`
		}
		if !sc.NoCheckConfig {
			extra += `,"checks":{}`
		}
		projectRepo := repo
		if slices.Contains(sc.OwnRepos, e.Project) {
			if projectRepo, err = ownRepo(e.Project); err != nil {
				return err
			}
		}
		if err := servertest.WriteProjectRepo(f.store, e.Project, projectRepo, extra); err != nil {
			return err
		}
		if isMap {
			if out, err := coreseed.RunGx(f.gx, f.env, "", []string{"tickets", "set", addr, "--design-step", sc.DesignSteps[addr]}); err != nil {
				return fmt.Errorf("set design step of %s: %w\n%s", addr, err, out)
			}
		}
	}
	if err := coreseed.Archived(f.store, f.root, sc.Archived); err != nil {
		return err
	}
	if err := coreseed.SeedJudges(f.stateD, sc.Judges); err != nil {
		return err
	}
	if sc.FakeGH != nil {
		return f.gh().SeedPRFlow(f.store, sc)
	}
	return nil
}

// initRepo makes a git repo in dir with one commit.
func (f *fixture) initRepo(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("# "+filepath.Base(dir)+"\n"), 0o644); err != nil {
		return err
	}
	for _, args := range [][]string{{"init", "-b", "main"}, {"add", "."}, {"commit", "-m", "fixture"}} {
		if err := f.git(dir, args...); err != nil {
			return err
		}
	}
	return nil
}

// git runs a git command in dir with the fixture's identity.
// git runs a git command, again while it meets a worktree entry that another
// process is still writing: the server adds worktrees beside the post-start
// steps, and git takes no lock between them.
func (f *fixture) git(dir string, args ...string) error {
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		_, stderr, err := git.Run(dir, f.env, args...)
		if err == nil || !halfWrittenWorktree.MatchString(stderr) || time.Now().After(deadline) {
			return err
		}
		// git has made the -b branch by the time it reads the other entries.
		if i := slices.Index(args, "-b"); i >= 0 && args[0] == "worktree" {
			args = slices.Clone(args)
			args[i] = "-B"
		}
	}
}

var halfWrittenWorktree = regexp.MustCompile(`failed to read \S*worktrees/\S+/commondir`)

// linkSession marks the session id a design session of the map at addr.
func (f *fixture) linkSession(id, addr string) error {
	cmd := exec.Command(f.gx, "agent", "link", addr)
	cmd.Env = append(slices.Clone(f.env), holder.AgentSessionEnv+"="+id)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("link %s to %s: %w\n%s", id, addr, err, out)
	}
	return nil
}
