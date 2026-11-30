//go:build ignore

// PROTOTYPE, throwaway. Driver of the Judge benchmark (gx:optimize-triage/13),
// after the Write worker benchmark driver. It runs jobs of jobs.json through gx's PTY
// runner with the locked-down launches of "Codex worker gx command" (09), waits for
// each turn to end in the agent's own transcript and records where that transcript is.
// Run it through run.sh (scrubbed env), which prepare.py writes.
//
//	go build -o /private/tmp/gx-triage-judge-bench/driver docs/research/optimize-triage-13/driver.go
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
	bench       = "/private/tmp/gx-triage-judge-bench"
	claudeModel = "claude-sonnet-5-5"
	codexModel  = "gpt-6.2-sol"
	// atOnce is the judge cap of the design: two workers run at the same time.
	atOnce = 2
	// Expected list price of one Claude judge, used to hold back new starts.
	judgeUSD = 0.6
	// Expected Codex weekly points of one judge.
	judgePoints = 0.5
)

// stopFile stops new starts after any fault, until a person (or agent) removes it.
const stopFile = bench + "/STOP"

type job struct {
	ID      string   `json:"id"`
	Harness string   `json:"harness"`
	Row     int      `json:"row"`
	Tools   []string `json:"tools"` // gx MCP tools; none means no MCP server
	Refuse  int      `json:"refuse"`
	// Disallow is passed to Claude as --disallowedTools.
	Disallow []string `json:"disallow"`
	// Open drops --restricted on Claude; Daemon drops --no-daemon on Codex.
	Open bool `json:"open"`
	// Check runs gx's publish checks on tickets.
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
	args := []string{"-I", "-B", m.script, "--state", bench + "/mcp/" + j.ID,
		"--open", fmt.Sprintf("%s/inputs/%d/open.json", bench, j.Row),
		"--repo", m.repo, "--revision", m.revision, "--tools", strings.Join(j.Tools, ",")}
	if j.Check {
		// The check checkout is at the benchmark revision, never a worktree.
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
	// Two judges share one cwd, so a Codex fallback match must carry the job's marker.
	marker := []byte("judge run " + label + ".")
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
		data, _ := os.ReadFile(path)
		if err == nil && p["cwd"] == cwd && !at.Before(began.Add(-time.Second)) && bytes.Contains(data, marker) {
			return path
		}
	}
	return ""
}

// guard enforces the spend stop lines across every run recorded in results/,
// the blind judges and the probes included.
type guard struct {
	mu                    sync.Mutex
	claudeStop, reserve   float64
	codexStart, codexStop float64
	live                  map[string]string // job id -> claude transcript
}

// blindUSD is what the blind judges cost so far.
func blindUSD() (usd float64) {
	files, _ := filepath.Glob(bench + "/judge/*.result.json")
	for _, file := range files {
		data, err := os.ReadFile(file)
		var m map[string]any
		if err != nil || json.Unmarshal(data, &m) != nil {
			// An unfinished judge counts as its whole budget.
			usd += 1.5
			continue
		}
		usd += num(m, "total_cost_usd")
	}
	return usd
}

func (g *guard) claudeTotal() float64 {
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
	total := blindUSD()
	for p := range paths {
		total += claudeUSD(p)
	}
	return total
}

// room says why a new job of kind must not start, or "".
func (g *guard) room(kind string, running int) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if kind == "codex" {
		used := codexNow()
		if used < 0 {
			return "codex meter unreadable"
		}
		if next := used - g.codexStart + judgePoints*float64(running+1); next >= g.codexStop-0.5 {
			return fmt.Sprintf("codex stop line: %.0f%% used, start %.0f%%", used, g.codexStart)
		}
		return ""
	}
	if total := g.claudeTotal(); total+judgeUSD*float64(running+1)+g.reserve >= g.claudeStop {
		return fmt.Sprintf("claude stop line: $%.2f spent, $%.2f held for blind judges", total, g.reserve)
	}
	return ""
}

func (g *guard) over(kind, id, path string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if kind == "codex" {
		// One point below the line: the meter is whole percent and a second worker may run.
		if used := codexUsed(path); used >= 0 && used-g.codexStart >= g.codexStop-1 {
			return fmt.Sprintf("codex stop line: %.0f%% used, start %.0f%%", used, g.codexStart)
		}
		return ""
	}
	g.live[id] = path
	// Headroom of $0.5 for the requests already in flight.
	if total := g.claudeTotal(); total >= g.claudeStop-0.5 {
		return fmt.Sprintf("claude stop line: $%.2f", total)
	}
	return ""
}

// codexNow is the newest weekly percentage of any Codex session of the last two days.
func codexNow() float64 {
	files, _ := filepath.Glob(filepath.Join(os.Getenv("HOME"), ".codex/sessions/*/*/*/*.jsonl"))
	newest, used := "", -1.0
	for _, path := range files {
		info, err := os.Stat(path)
		if err != nil || time.Since(info.ModTime()) > 48*time.Hour {
			continue
		}
		scan(path, func(m map[string]any) {
			limits := sub(sub(m, "payload"), "rate_limits")
			stamp, _ := m["timestamp"].(string)
			if limits["limit_id"] == "codex" && stamp > newest {
				if w := sub(limits, "primary"); num(w, "window_minutes") == 10080 {
					newest, used = stamp, num(w, "used_percent")
				}
			}
		})
	}
	return used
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
	ids := flag.String("jobs", "", "comma separated job ids, run two at a time")
	holder := flag.String("holder", bench+"/bin/gx", "gx binary that hosts agents")
	python := flag.String("python", "", "absolute python3 that runs the MCP server")
	repo := flag.String("repo", "", "repo the git history tool reads")
	revision := flag.String("revision", "", "newest commit the git history tool shows")
	claudeStop := flag.Float64("claude-stop", 35, "Claude list price stop line, all runs, USD")
	reserve := flag.Float64("reserve", 11, "USD held back from new starts for the blind judges")
	codexStart := flag.Float64("codex-start", -1, "Codex weekly percent before the first run")
	codexStop := flag.Float64("codex-stop", 9, "Codex weekly points stop line")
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
	p := &nativerunner.Pty{Root: bench + "/a", Holder: []string{*holder, "agent-holder"},
		Env: []string{"HOME=" + os.Getenv("HOME")}, StartTimeout: 90 * time.Second,
		// No loop tool bans and no loop system prompt: a worker is not a ticket agent.
		AllowDialogs: true}
	g := &guard{claudeStop: *claudeStop, reserve: *reserve, codexStart: *codexStart, codexStop: *codexStop,
		live: map[string]string{}}
	m := mcpPaths{python: *python, script: bench + "/bin/mcp.py", repo: *repo, revision: *revision}
	var wg sync.WaitGroup
	slots := make(chan struct{}, atOnce)
	for _, j := range todo {
		slots <- struct{}{}
		running := len(slots) - 1
		if _, err := os.Stat(stopFile); err == nil {
			fmt.Println("STOP file present: not started", j.ID)
			break
		}
		if why := g.room(j.Harness, running); why != "" {
			fmt.Println("not started", j.ID, why)
			<-slots
			continue
		}
		// One shot: a job is claimed by creating its result file, so no call starts it twice.
		f, err := os.OpenFile(fmt.Sprintf("%s/results/%s.json", bench, j.ID), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			fmt.Println("already claimed", j.ID)
			<-slots
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			r := run(p, g, m, j)
			if r.Error != "" {
				_ = os.WriteFile(stopFile, []byte(j.ID+": "+r.Error+"\n"), 0o600)
			}
			if err := json.NewEncoder(f).Encode(r); err != nil {
				panic(err)
			}
			if err := f.Close(); err != nil {
				panic(err)
			}
			fmt.Println(j.ID, int(r.Secs), "s", r.Error)
		}()
	}
	wg.Wait()
}
