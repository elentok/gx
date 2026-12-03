package limits

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/judges"
	"github.com/elentok/gx/tickets"
)

// The sample is found through the address that the agent's label and epic give,
// also for an epic name the label truncates.
func TestJudgeUsage_SampleInTheJudgeHomeReachesTheGate(t *testing.T) {
	t.Parallel()
	for _, epic := range []string{tickets.OneOffsEpic, "an-epic-name-too-long-for-an-agent-label"} {
		t.Run(epic, func(t *testing.T) {
			t.Parallel()
			r := newCodexUsageRig(t)
			s := r.server()
			j := judges.New(judges.Deps{StateDir: r.stateDir})
			s.projects.SetSavedCodexHome(j.Records.SavedCodexHome)
			judge := tickets.Address{Project: "proj", Epic: epic, ID: "01"}
			if err := os.WriteFile(filepath.Join(r.codexHome, "auth.json"), []byte("{}"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := j.Create(judge, tickets.Address{Project: "proj", Epic: "follow-ups", ID: "02"}, ""); err != nil {
				t.Fatal(err)
			}
			home, err := j.Records.PrepareCodexHome(judge, r.codexHome)
			if err != nil {
				t.Fatal(err)
			}

			label := worktree.IterationLabel(judge.Epic, judge.ID)
			dir := filepath.Join(nativerunner.AgentsRoot(r.stateDir, "proj"), label)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			meta, err := json.Marshal(nativerunner.Meta{Runner: "pty", Harness: "codex", Label: label, Epic: epic, SessionID: "sess-judge", Cwd: "/repo/judge"})
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, nativerunner.MetaFile), meta, 0o644); err != nil {
				t.Fatal(err)
			}
			now := time.Now()
			judgeRig := &codexUsageRig{usageRig: r.usageRig, codexHome: home}
			judgeRig.writeCodexRollout("judge", now, codexWindowJSON(99, 300, now.Add(time.Hour)), "")

			s.scanUsage()

			if got, held := s.UsageGate(agent.AgentCodex, now); !held {
				t.Errorf("codex gate = %q, %v; want the judge's 99%% sample to hold it", got, held)
			}
		})
	}
}
