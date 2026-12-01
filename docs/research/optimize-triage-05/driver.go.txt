//go:build ignore

// Throwaway driver of the Group size benchmark (gx:optimize-triage/05), after
// the Startup cost benchmark driver. It runs one wave of workers through gx's
// PTY runner, waits for each reply in the agent's own transcript and records
// where that transcript is. Run it with a scrubbed env (run.sh).
//
//	go build -o /private/tmp/gx-triage-group-bench/driver docs/research/optimize-triage-05/driver.go
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/agent"
)

const (
	bench       = "/private/tmp/gx-triage-group-bench"
	claudeModel = "claude-sonnet-5-5"
	codexModel  = "gpt-6.2-sol"
	maxWave     = 6
)

type job struct {
	ID     string   `json:"id"`
	Group  int      `json:"group"`
	Arm    string   `json:"arm"`
	Rows   []string `json:"-"`
	RawIDs []int    `json:"rows"`
	Prompt string   `json:"prompt"`
}

type result struct {
	Job        string  `json:"job"`
	Kind       string  `json:"kind"`
	Arm        string  `json:"arm"`
	Group      int     `json:"group"`
	Rows       []int   `json:"rows"`
	SessionID  string  `json:"session_id"`
	Transcript string  `json:"transcript"`
	Began      string  `json:"began"`
	Ended      string  `json:"ended"`
	StartSecs  float64 `json:"start_seconds"`
	Secs       float64 `json:"seconds"`
	Error      string  `json:"error,omitempty"`
}

// Claude lean launch of the Startup cost benchmark.
func claudeArgs() []string {
	return []string{"--model", claudeModel, "--effort", "medium",
		"--setting-sources", "project,local", "--strict-mcp-config", "--disable-slash-commands",
		"--tools", "Read,Grep,Glob"}
}

// Codex lean launch of the Startup cost benchmark, with the read restriction of
// the Rubric calibration benchmark in place of the default workspace sandbox.
func codexArgs(cwd string) []string {
	base := agent.AgentArgs(agent.AgentCodex, cwd, bench+"/scratch", "bench", codexModel, "low")
	var args []string
	for i := 0; i < len(base); i++ {
		if base[i] == "--approve-for-me" {
			continue
		}
		if base[i] == "-c" && strings.HasPrefix(base[i+1], "sandbox_workspace_write.") {
			i++
			continue
		}
		args = append(args, base[i])
	}
	args = append(args, "--disable", "apps", "--disable", "plugins", "--disable", "computer_use",
		"--disable", "browser_use", "--disable", "image_generation",
		"-c", "include_apps_instructions=false")
	for _, name := range []string{"gopls-mcp", "node_repl"} {
		args = append(args, "-c", "mcp_servers."+name+".enabled=false")
	}
	args = append(args, "-c", "skills.include_instructions=false",
		"--disable", "multi_agent", "--disable", "goals")
	profile := fmt.Sprintf(`permissions.bench.filesystem={":minimal"="read","/private/tmp"="none","/tmp"="none",%q="read"}`, cwd)
	return append(args, "-c", profile, "-c", `default_permissions="bench"`,
		"-c", `approval_policy="never"`, "-c", `web_search="disabled"`)
}

// scan calls fn for each JSON line of path.
func scan(path string, fn func(map[string]any)) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	s := bufio.NewScanner(bytes.NewReader(data))
	s.Buffer(nil, 64<<20)
	for s.Scan() {
		var m map[string]any
		if json.Unmarshal(s.Bytes(), &m) == nil {
			fn(m)
		}
	}
}

// reply reports whether the turn ended, and whether its reply holds the marker.
func reply(kind, path, marker string) (ended, marked bool) {
	scan(path, func(m map[string]any) {
		if kind == "codex" {
			p, _ := m["payload"].(map[string]any)
			if p == nil || p["type"] != "task_complete" {
				return
			}
			msg, _ := p["last_agent_message"].(string)
			ended, marked = true, marked || strings.Contains(msg, marker)
			return
		}
		msg, _ := m["message"].(map[string]any)
		if m["type"] != "assistant" || msg == nil || msg["stop_reason"] != "end_turn" {
			return
		}
		content, _ := msg["content"].([]any)
		for _, c := range content {
			block, _ := c.(map[string]any)
			if text, ok := block["text"].(string); ok {
				ended, marked = true, marked || strings.Contains(text, marker)
			}
		}
	})
	return ended, marked
}

func transcript(kind, root, label, sessionID, cwd string) string {
	home := os.Getenv("HOME")
	if kind == "claude" {
		slug := strings.NewReplacer("/", "-", ".", "-").Replace(cwd)
		return filepath.Join(home, ".claude/projects", slug, sessionID+".jsonl")
	}
	id := harness.ReadCodexSessionID(filepath.Join(root, label))
	if id == "" {
		return ""
	}
	found, _ := filepath.Glob(filepath.Join(home, ".codex/sessions/*/*/*/*"+id+".jsonl"))
	if len(found) == 0 {
		return ""
	}
	return found[0]
}

func run(p *nativerunner.Pty, kind string, j job, marker string) (r result) {
	cwd := bench + "/snapshot"
	r = result{Job: j.ID, Kind: kind, Arm: j.Arm, Group: j.Group, Rows: j.RawIDs}
	args := claudeArgs()
	if kind == "codex" {
		args = codexArgs(cwd)
	}
	limit := time.Duration(4+3*len(j.RawIDs)) * time.Minute
	label := kind[:1] + "-" + j.ID
	began := time.Now()
	r.Began = began.UTC().Format(time.RFC3339Nano)
	defer func() { r.Ended = time.Now().UTC().Format(time.RFC3339Nano) }()
	s, err := p.Start(agentrunner.StartOptions{Label: label, Epic: "bench", Cwd: cwd,
		Kind: agentrunner.Kind(kind), Args: slices.Clone(args), NoAdopt: true})
	if err != nil {
		r.Error = "start: " + err.Error()
		return r
	}
	defer func() {
		if err := p.Stop(s); err != nil {
			fmt.Println(label, "stop:", err)
		}
	}()
	r.SessionID = s.SessionID
	r.StartSecs = time.Since(began).Seconds()
	asked := time.Now()
	defer func() { r.Secs = time.Since(asked).Seconds() }()
	if err := p.PromptLaunch(context.Background(), s, j.Prompt, nil); err != nil {
		r.Error = "prompt: " + err.Error()
		r.Transcript = transcript(kind, p.Root, label, s.SessionID, cwd)
		return r
	}
	var endedAt time.Time
	for {
		r.Transcript = transcript(kind, p.Root, label, s.SessionID, cwd)
		if r.Transcript != "" {
			ended, marked := reply(kind, r.Transcript, marker)
			if marked {
				return r
			}
			if ended && endedAt.IsZero() {
				endedAt = time.Now()
			}
			if ended && time.Since(endedAt) > 30*time.Second {
				r.Error = "turn ended without the marker"
				return r
			}
		}
		if st, err := p.Status(s); err == nil && st.State == agentrunner.StateBlocked {
			r.Error = fmt.Sprintf("blocked: %s %s", st.BlockedKind, st.BlockedReason)
			return r
		}
		if time.Since(asked) > limit {
			r.Error = "timeout"
			return r
		}
		time.Sleep(2 * time.Second)
	}
}

func main() {
	kind := flag.String("harness", "", "claude or codex")
	ids := flag.String("jobs", "", "comma separated job ids, at most six")
	probe := flag.String("probe", "", "run one probe with this label and prompt file")
	holder := flag.String("holder", bench+"/gx", "gx binary that hosts agents")
	flag.Parse()
	// The PTY runner's statusline runs this executable as "claude statusline".
	// Without this exit that call starts workers.
	if flag.NArg() > 0 || (*kind != "claude" && *kind != "codex") {
		return
	}
	var todo []job
	marker := `"verdict"`
	if *probe != "" {
		label, file, _ := strings.Cut(*probe, ":")
		text, err := os.ReadFile(file)
		if err != nil {
			panic(err)
		}
		todo, marker = []job{{ID: label, Arm: "probe", Prompt: strings.TrimSpace(string(text))}}, "PROBE-DONE"
	} else {
		data, err := os.ReadFile(bench + "/jobs.json")
		if err != nil {
			panic(err)
		}
		var all []job
		if err := json.Unmarshal(data, &all); err != nil {
			panic(err)
		}
		for id := range strings.SplitSeq(*ids, ",") {
			i := slices.IndexFunc(all, func(j job) bool { return j.ID == id })
			if i < 0 {
				panic("unknown job " + id)
			}
			todo = append(todo, all[i])
		}
	}
	if len(todo) > maxWave {
		panic("wave over the cap")
	}
	// Each job is claimed by creating its result file, so no call starts it twice.
	files := make([]*os.File, len(todo))
	for i, j := range todo {
		f, err := os.OpenFile(fmt.Sprintf("%s/results/%s-%s.json", bench, *kind, j.ID), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			panic(err)
		}
		files[i] = f
	}
	p := &nativerunner.Pty{Root: bench + "/a", Holder: []string{*holder, "agent-holder"},
		Env: []string{"HOME=" + os.Getenv("HOME")}, StartTimeout: 90 * time.Second}
	var wg sync.WaitGroup
	for i, j := range todo {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := run(p, *kind, j, marker)
			if err := json.NewEncoder(files[i]).Encode(r); err != nil {
				panic(err)
			}
			if err := files[i].Close(); err != nil {
				panic(err)
			}
			fmt.Println(*kind, j.ID, int(r.Secs), "s", r.Error)
		}()
	}
	wg.Wait()
}
