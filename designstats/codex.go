package designstats

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/ralphloop/metrics"
)

// rollout is one Codex thread's file.
type rollout struct {
	path string
	meta codexsession.ChildMeta
}

// codexAgents reads the Design's Codex main rollouts and those of every
// subagent whose chain of parents leads to one of them.
func codexAgents(home string, design designRef) ([]agent, error) {
	rollouts, err := listRollouts(home)
	if err != nil {
		return nil, err
	}
	ids := slices.Sorted(maps.Keys(rollouts))

	mains := map[string]bool{}
	for _, id := range ids {
		r := rollouts[id]
		if r.meta.ParentThreadID != "" {
			continue
		}
		take, err := design.takes(id, r.meta.Cwd,
			func() (bool, error) {
				raw, err := readRollout(r.path)
				return mentionsStep(raw), err
			},
			func() ([]toolCall, error) {
				a, err := readCodexAgent(r.path)
				return a.calls, err
			})
		if err != nil {
			return nil, err
		}
		mains[id] = take
	}

	var agents []agent
	for _, id := range ids {
		if !mains[rootOf(rollouts, id)] {
			continue
		}
		a, ok, err := codexAgentOf(rollouts[id])
		if err != nil {
			return nil, err
		}
		if ok {
			agents = append(agents, a)
		}
	}
	return agents, nil
}

// codexAgentOf reads one rollout as an agent; ok is false for an empty one.
func codexAgentOf(r rollout) (a agent, ok bool, err error) {
	a, err = readCodexAgent(r.path)
	if err != nil || len(a.lines) == 0 {
		return agent{}, false, err
	}
	a.kind = mainAgent
	if r.meta.ParentThreadID != "" {
		a.kind = codexKind(r.meta.AgentPath)
		a.label = path.Base(r.meta.AgentPath)
		a.id = a.label
	}
	return a, true, nil
}

// CodexSessionSteps is SessionSteps for the Codex Design whose root thread is
// root: the Spec grilling windows of its rollouts and the thread ids of its
// Claim check subagents.
func CodexSessionSteps(home, root string) (steps DesignSteps, claimThreads []string, err error) {
	rollouts, err := listRollouts(home)
	if err != nil {
		return DesignSteps{}, nil, err
	}
	var agents []agent
	for _, id := range slices.Sorted(maps.Keys(rollouts)) {
		if rootOf(rollouts, id) != root {
			continue
		}
		a, ok, err := codexAgentOf(rollouts[id])
		if err != nil {
			return DesignSteps{}, nil, err
		}
		if !ok {
			continue
		}
		if a.kind == claimAgent {
			claimThreads = append(claimThreads, id)
		}
		agents = append(agents, a)
	}
	return findMarks(agents, "", "").steps, claimThreads, nil
}

// listRollouts maps each thread id under home to its rollout. Of several files
// of one thread the earlier directory and the plain file win. An unreadable file
// is skipped, or it would stop the measure of every thread beside it.
func listRollouts(home string) (map[string]rollout, error) {
	out := map[string]rollout{}
	if home == "" {
		return out, nil
	}
	for _, dir := range []string{"sessions", "archived_sessions"} {
		for _, suffix := range []string{".jsonl", ".jsonl.zst"} {
			err := filepath.WalkDir(filepath.Join(home, dir), func(file string, entry fs.DirEntry, walkErr error) error {
				if walkErr != nil || entry.IsDir() || !strings.HasSuffix(file, suffix) {
					return walkErr
				}
				meta, err := codexsession.ReadChildMeta(file)
				if err != nil {
					slog.Warn("codex rollout unreadable", "path", file, "err", err)
					return nil
				}
				if _, found := out[meta.ID]; meta.ID != "" && !found {
					out[meta.ID] = rollout{path: file, meta: meta}
				}
				return nil
			})
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		}
	}
	return out, nil
}

// rootOf follows id's parents as far as they are known.
func rootOf(rollouts map[string]rollout, id string) string {
	visited := map[string]bool{}
	for !visited[id] {
		visited[id] = true
		parent := rollouts[id].meta.ParentThreadID
		if parent == "" {
			break
		}
		id = parent
	}
	return id
}

func readRollout(file string) ([]byte, error) {
	f, err := codexsession.OpenRollout(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(f)
	// The substring check needs no more than what decodes.
	if errors.Is(err, io.ErrUnexpectedEOF) {
		err = nil
	}
	return bytes.TrimSpace(raw), err
}

// codexKind is the kind of the subagent at agentPath, whose last element is the
// spawn's task_name.
func codexKind(agentPath string) agentKind {
	name := path.Base(agentPath)
	if name == "claim_check_1" || name == "claim_check_2" {
		return claimAgent
	}
	desc := strings.ReplaceAll(strings.ReplaceAll(name, "_", " "), "re review", "re-review")
	kind := subagentKind(desc)
	if kind == otherAgent && slices.Contains(strings.Fields(desc), "spec") {
		return specAgent
	}
	return kind
}

// IsCodexSpecAgent reports whether a Codex subagent with this agent path is a
// spec writer run.
func IsCodexSpecAgent(agentPath string) bool { return codexKind(agentPath) == specAgent }

// readCodexAgent gives a rollout the shape of a Claude transcript, each shell
// command a Bash call.
func readCodexAgent(file string) (agent, error) {
	t, err := codexsession.ReadTimeline(file)
	if err != nil {
		return agent{}, err
	}
	a := agent{results: map[string]toolResult{}}
	for _, l := range t.Lines {
		a.lines = append(a.lines, activity{at: l.At, afterWait: l.AfterWait})
	}
	for i, c := range t.Commands {
		call := toolCall{at: c.Started, name: "Bash", id: strconv.Itoa(i)}
		call.input.Command = c.Script
		a.calls = append(a.calls, call)
		a.results[call.id] = toolResult{at: c.Ended, failed: c.Failed}
	}
	for _, r := range t.Requests {
		a.responses = append(a.responses, response{
			at:     r.At,
			cost:   metrics.CodexRequestCost(r),
			model:  r.Model,
			tokens: int(r.Input + r.Output),
			// A Codex input already includes both cache counts.
			context: int(r.Input),
		})
	}
	for _, c := range t.ToolCalls {
		a.toolIDs = append(a.toolIDs, c.ID)
		switch c.Name {
		case "send_message", "followup_task", "send_input":
			var args struct {
				Target string `json:"target"`
			}
			// A call of another shape names no target.
			_ = json.Unmarshal([]byte(c.Arguments), &args)
			a.sent = append(a.sent, sentMessage{at: c.At, id: c.ID, to: args.Target})
		}
	}
	return a, nil
}
