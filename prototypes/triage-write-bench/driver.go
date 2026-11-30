//go:build ignore

// PROTOTYPE, throwaway. Driver of the Write worker benchmark (gx:optimize-triage/10),
// after the Group size benchmark driver. It runs jobs of jobs.json through gx's PTY
// runner with the locked-down launches of "Codex worker gx command" (09), waits for
// each turn to end in the agent's own transcript and records where that transcript is.
// Run it through run.sh (scrubbed env), which prepare.py writes.
//
//	go build -o /private/tmp/gx-triage-write-bench/driver prototypes/triage-write-bench/driver.go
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
	"syscall"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
)

const (
	bench       = "/private/tmp/gx-triage-write-bench"
	claudeModel = "claude-sonnet-5-5"
	codexModel  = "gpt-6.2-sol"
	maxWave     = 6
)

type job struct {
	ID      string   `json:"id"`
	Harness string   `json:"harness"`
	Rows    []int    `json:"rows"`
	Tools   []string `json:"tools"` // gx MCP tools; none means no MCP server
	Refuse  int      `json:"refuse"`
	// Disallow is passed to Claude as --disallowedTools.
	Disallow []string `json:"disallow"`
	// Open drops --restricted on Claude; Daemon drops --no-daemon on Codex.
	Open bool `json:"open"`
	// Compact serves today's verdict reply; Check runs gx's publish checks on tickets.
	Compact bool   `json:"compact"`
	Check   bool   `json:"check"`
	Daemon  bool   `json:"daemon"`
	Cwd     string `json:"cwd"`
	Minutes int    `json:"minutes"`
	Prompt  string `json:"prompt"`
}

type result struct {
	job
	SessionID  string   `json:"session_id"`
	Transcript string   `json:"transcript"`
	Began      string   `json:"began"`
	Ended      string   `json:"ended"`
	StartSecs  float64  `json:"start_seconds"`
	Secs       float64  `json:"seconds"`
	Args       []string `json:"args"`
	Error      string   `json:"error,omitempty"`
}

type mcpPaths struct{ python, script, repo, revision string }

func mcpArgs(m mcpPaths, j job) []string {
	rows := make([]string, len(j.Rows))
	for i, r := range j.Rows {
		rows[i] = fmt.Sprint(r)
	}
	args := []string{"-I", "-B", m.script, "--state", bench + "/mcp/" + j.ID, "--rows", strings.Join(rows, ","),
		"--repo", m.repo, "--revision", m.revision, "--tools", strings.Join(j.Tools, ","),
		"--refuse", fmt.Sprint(j.Refuse)}
	if j.Compact {
		args = append(args, "--compact")
	}
	if j.Check {
		// The checkout must be at the benchmark revision: the 2026-11-30 run passed m.repo
		// (a newer worktree) here, so its check refusals were judged against newer code.
		args = append(args, "--check-gx", bench+"/bin/gx", "--check-repo", bench+"/checkrepo",
			"--check-home", bench+"/check/home", "--epic", j.ID)
	}
	return args
}

// The locked-down Claude launch of "Codex worker gx command".
func claudeArgs(m mcpPaths, j job) []string {
	args := []string{"--model", claudeModel, "--effort", "medium", "--strict-mcp-config",
		"--disable-slash-commands", "--tools", "Read,Grep,Glob"}
	if j.Open {
		args = append(args, "--setting-sources", "project,local")
	} else {
		args = append(args, "--restricted")
	}
	if len(j.Tools) > 0 {
		config, err := json.Marshal(map[string]any{"mcpServers": map[string]any{"gx_triage": map[string]any{
			"type": "stdio", "command": m.python, "args": mcpArgs(m, j), "alwaysLoad": true}}})
		if err != nil {
			panic(err)
		}
		var allowed []string
		for _, t := range j.Tools {
			allowed = append(allowed, "mcp__gx_triage__"+t)
		}
		args = append(args, "--mcp-config", string(config), "--allowedTools", strings.Join(allowed, ","))
	}
	if len(j.Disallow) > 0 {
		args = append(args, "--disallowedTools", strings.Join(j.Disallow, ","))
	}
	// Wins over the "auto" the runner adds first.
	return append(args, "--permission-mode", "dontAsk")
}

func tomlList(values []string) string {
	quoted := make([]string, len(values))
	for i, v := range values {
		quoted[i] = fmt.Sprintf("%q", v)
	}
	return "[" + strings.Join(quoted, ",") + "]"
}

// The locked-down Codex launch of "Codex worker gx command" on the lean flags of
// the Startup cost benchmark.
func codexArgs(m mcpPaths, j job) []string {
	base := harness.CodexArgs(harness.CodexArgsInput{Model: codexModel, Effort: "low"})
	var args []string
	if j.Daemon == false {
		args = append(args, "--no-daemon")
	}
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
		"--disable", "multi_agent", "--disable", "goals",
		"-c", "include_apps_instructions=false", "-c", "skills.include_instructions=false",
		"-c", "agents.enabled=false")
	for _, name := range []string{"gopls-mcp", "node_repl"} {
		args = append(args, "-c", "mcp_servers."+name+".enabled=false")
	}
	profile := fmt.Sprintf(`permissions.gx-worker.filesystem={":minimal"="read","/private/tmp"="deny",`+
		`"/private/var/tmp"="deny","/tmp"="deny",%q="read"}`, j.Cwd)
	args = append(args, "-c", `default_permissions="gx-worker"`, "-c", profile,
		"-c", `approval_policy="never"`, "-c", `web_search="disabled"`)
	if len(j.Tools) > 0 {
		args = append(args, "-c", fmt.Sprintf("mcp_servers.gx_triage={command=%q,args=%s,required=true,"+
			"enabled_tools=%s,default_tools_approval_mode='approve',omit_tools_from=['deferred','code_mode']}",
			m.python, tomlList(mcpArgs(m, j)), tomlList(j.Tools)))
	}
	return args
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

func sub(m map[string]any, key string) map[string]any {
	v, _ := m[key].(map[string]any)
	return v
}

func num(m map[string]any, key string) float64 {
	v, _ := m[key].(float64)
	return v
}

// ended reports whether the turn has its final reply.
func ended(kind, path string) (done bool) {
	scan(path, func(m map[string]any) {
		if kind == "codex" {
			done = done || sub(m, "payload")["type"] == "task_complete"
			return
		}
		done = done || (m["type"] == "assistant" && sub(m, "message")["stop_reason"] == "end_turn")
	})
	return done
}

// claudeUSD is the list price of one transcript.
func claudeUSD(path string) (usd float64) {
	usage := map[string]map[string]any{}
	scan(path, func(m map[string]any) {
		msg := sub(m, "message")
		if m["type"] == "assistant" && sub(msg, "usage") != nil {
			id, _ := msg["id"].(string)
			usage[id] = sub(msg, "usage")
		}
	})
	for _, u := range usage {
		hour := num(sub(u, "cache_creation"), "ephemeral_1h_input_tokens")
		usd += (num(u, "input_tokens")*2 + hour*4 + (num(u, "cache_creation_input_tokens")-hour)*2.5 +
			num(u, "cache_read_input_tokens")*0.1 + num(u, "output_tokens")*10) / 1e6
	}
	return usd
}

// codexUsed is the newest weekly percentage in one rollout, or -1.
func codexUsed(path string) float64 {
	used := -1.0
	scan(path, func(m map[string]any) {
		limits := sub(sub(m, "payload"), "rate_limits")
		if limits["limit_id"] == "codex" {
			if w := sub(limits, "primary"); num(w, "window_minutes") == 10080 {
				used = num(w, "used_percent")
			}
		}
	})
	return used
}

func transcript(kind, root, label, sessionID, cwd string, began time.Time) string {
	home := os.Getenv("HOME")
	if kind == "claude" {
		slug := strings.NewReplacer("/", "-", ".", "-").Replace(cwd)
		return filepath.Join(home, ".claude/projects", slug, sessionID+".jsonl")
	}
	if id := harness.ReadCodexSessionID(filepath.Join(root, label)); id != "" {
		found, _ := filepath.Glob(filepath.Join(home, ".codex/sessions/*/*/*/*"+id+".jsonl"))
		if len(found) > 0 {
			return found[0]
		}
	}
	// A daemon session may not see the runner's env: match the cwd and the start.
	found, _ := filepath.Glob(filepath.Join(home, ".codex/sessions", time.Now().Format("2006/01/02"), "*.jsonl"))
	for _, path := range found {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		line, _ := bufio.NewReader(f).ReadBytes('\n')
		_ = f.Close()
		var m map[string]any
		if json.Unmarshal(line, &m) != nil {
			continue
		}
		p := sub(m, "payload")
		stamp, _ := p["timestamp"].(string)
		at, err := time.Parse(time.RFC3339Nano, stamp)
		if err == nil && p["cwd"] == cwd && !at.Before(began.Add(-time.Second)) {
			return path
		}
	}
	return ""
}

// guard enforces the spend stop lines across every run recorded in results/.
type guard struct {
	mu                    sync.Mutex
	claudeStop            float64
	codexStart, codexStop float64
	live                  map[string]string // job id -> claude transcript
}

func (g *guard) over(kind, id, path string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if kind == "codex" {
		if used := codexUsed(path); used >= 0 && used-g.codexStart >= g.codexStop {
			return fmt.Sprintf("codex stop line: %.0f%% used, start %.0f%%", used, g.codexStart)
		}
		return ""
	}
	g.live[id] = path
	paths := map[string]bool{}
	for _, p := range g.live {
		paths[p] = true
	}
	old, _ := filepath.Glob(bench + "/results/*.json")
	for _, file := range old {
		var r result
		if data, err := os.ReadFile(file); err == nil && json.Unmarshal(data, &r) == nil && r.Harness == "claude" {
			paths[r.Transcript] = true
		}
	}
	total := 0.0
	for p := range paths {
		total += claudeUSD(p)
	}
	if total >= g.claudeStop {
		return fmt.Sprintf("claude stop line: $%.2f", total)
	}
	return ""
}

func run(p *nativerunner.Pty, g *guard, m mcpPaths, j job) (r result) {
	r = result{job: j}
	if j.Harness == "codex" {
		r.Args = codexArgs(m, j)
	} else {
		r.Args = claudeArgs(m, j)
	}
	began := time.Now()
	r.Began = began.UTC().Format(time.RFC3339Nano)
	defer func() { r.Ended = time.Now().UTC().Format(time.RFC3339Nano) }()
	var env []string
	if j.Harness == "claude" {
		env = []string{"CLAUDE_CODE_PROMPT_CACHE_TTL=5m", "CLAUDE_CODE_SUBAGENT_PROMPT_CACHE_TTL=5m"}
	}
	s, err := p.Start(agentrunner.StartOptions{Label: j.ID, Epic: "bench", Cwd: j.Cwd,
		Kind: agentrunner.Kind(j.Harness), Args: slices.Clone(r.Args), Env: env, NoAdopt: true})
	if err != nil {
		r.Error = "start: " + err.Error()
		return r
	}
	defer func() {
		if err := p.Stop(s); err != nil {
			fmt.Println(j.ID, "stop:", err)
		}
	}()
	r.SessionID = s.SessionID
	r.StartSecs = time.Since(began).Seconds()
	// FINDING: Claude can send its first request while an MCP server is still
	// connecting, even with alwaysLoad. So wait for gx's own server to list its
	// tools, then let the other startup work settle.
	if len(j.Tools) > 0 {
		for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(200 * time.Millisecond) {
			data, _ := os.ReadFile(bench + "/mcp/" + j.ID + "/calls.jsonl")
			if bytes.Contains(data, []byte(`"tools/list"`)) {
				break
			}
			if time.Now().After(deadline) {
				r.Error = "gx MCP server never listed its tools"
				return r
			}
		}
	}
	time.Sleep(3 * time.Second)
	asked := time.Now()
	defer func() { r.Secs = time.Since(asked).Seconds() }()
	find := func() string { return transcript(j.Harness, p.Root, j.ID, s.SessionID, j.Cwd, began) }
	if err := p.PromptLaunch(context.Background(), s, j.Prompt, nil); err != nil {
		r.Error = "prompt: " + err.Error()
		r.Transcript = find()
		return r
	}
	for {
		if path := find(); path != "" {
			r.Transcript = path
			if why := g.over(j.Harness, j.ID, path); why != "" {
				r.Error = why
				return r
			}
			if ended(j.Harness, path) {
				return r
			}
		}
		if st, err := p.Status(s); err != nil {
			r.Error = "status: " + err.Error()
			return r
		} else if st.State == agentrunner.StateBlocked {
			r.Error = fmt.Sprintf("blocked: %v %s", st.BlockedKind, st.BlockedReason)
			return r
		}
		if time.Since(asked) > time.Duration(j.Minutes)*time.Minute {
			r.Error = "timeout"
			return r
		}
		time.Sleep(2 * time.Second)
	}
}

func main() {
	// HAZARD: the PTY runner's statusline runs this executable as
	// "claude statusline --agent-dir ...". Without this exit that call starts workers.
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		return
	}
	ids := flag.String("jobs", "", "comma separated job ids, at most six")
	holder := flag.String("holder", bench+"/bin/gx", "gx binary that hosts agents")
	python := flag.String("python", "", "absolute python3 that runs the MCP server")
	repo := flag.String("repo", "", "repo the git history tool reads")
	revision := flag.String("revision", "", "newest commit the git history tool shows")
	claudeStop := flag.Float64("claude-stop", 4, "Claude list price stop line, all runs, USD")
	codexStart := flag.Float64("codex-start", -1, "Codex weekly percent before the first run")
	codexStop := flag.Float64("codex-stop", 2, "Codex weekly points stop line")
	flag.Parse()
	if flag.NArg() > 0 || *ids == "" || *python == "" || *repo == "" || *revision == "" || *codexStart < 0 {
		fmt.Println("missing flags")
		os.Exit(2)
	}
	lock, err := os.OpenFile(bench+"/driver.lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		panic(err)
	}
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		fmt.Println("another driver runs:", err)
		os.Exit(1)
	}
	data, err := os.ReadFile(bench + "/jobs.json")
	if err != nil {
		panic(err)
	}
	var all, todo []job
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
	if len(todo) > maxWave {
		panic("wave over the cap")
	}
	// One shot: a job is claimed by creating its result file, so no call starts it twice.
	files := make([]*os.File, len(todo))
	for i, j := range todo {
		f, err := os.OpenFile(fmt.Sprintf("%s/results/%s.json", bench, j.ID), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			panic(err)
		}
		files[i] = f
	}
	p := &nativerunner.Pty{Root: bench + "/a", Holder: []string{*holder, "agent-holder"},
		Env: []string{"HOME=" + os.Getenv("HOME")}, StartTimeout: 90 * time.Second,
		// No loop tool bans and no loop system prompt: a worker is not a ticket agent.
		AllowDialogs: true}
	g := &guard{claudeStop: *claudeStop, codexStart: *codexStart, codexStop: *codexStop, live: map[string]string{}}
	m := mcpPaths{python: *python, script: bench + "/bin/mcp.py", repo: *repo, revision: *revision}
	var wg sync.WaitGroup
	for i, j := range todo {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := run(p, g, m, j)
			if err := json.NewEncoder(files[i]).Encode(r); err != nil {
				panic(err)
			}
			if err := files[i].Close(); err != nil {
				panic(err)
			}
			fmt.Println(j.ID, int(r.Secs), "s", r.Error)
		}()
	}
	wg.Wait()
}
