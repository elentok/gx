//go:build ignore

// PROTOTYPE, throwaway. Driver of the Batch build benchmark (gx:optimize-triage/12),
// after the Write worker benchmark driver. It runs the run dirs prepare.py built
// through gx's PTY runner with the server's implement launch, one session per open
// ticket (forked tickets included), and stops everything at the spend stop line.
//
//	go build -o ~/gx-bbench/bin/driver docs/research/optimize-triage-12/driver.go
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
	"regexp"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/agent"
)

const (
	model = "claude-sonnet-5-5"
	// closeVerbNote of server/sched/launch.go, which is not exported.
	closeVerbNote = "`gx tickets set --status done` is refused: gx decides `done` after you report `finished`, " +
		"and you close a follow-up with `gx tickets close`."
	maxSessions = 5 // per run: the first ticket and its forks
)

var bench = filepath.Join(os.Getenv("HOME"), "gx-bbench")

type session struct {
	Ticket     string  `json:"ticket"`
	SessionID  string  `json:"session_id"`
	Transcript string  `json:"transcript"`
	Began      string  `json:"began"`
	Seconds    float64 `json:"seconds"`
	Report     string  `json:"report"` // the ticket's iteration_status at the end
	Head       string  `json:"head"`
	Error      string  `json:"error,omitempty"`
}

type result struct {
	Job      string    `json:"job"`
	Args     []string  `json:"args"`
	Sessions []session `json:"sessions"`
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

// ended reports whether the last assistant message closed its turn.
func ended(path string) (done bool) {
	scan(path, func(m map[string]any) {
		switch m["type"] {
		case "assistant":
			done = sub(m, "message")["stop_reason"] == "end_turn"
		case "user":
			done = false
		}
	})
	return done
}

// usd is the list price of one session: its transcript and its subagents'.
func usd(path string) (total float64) {
	paths, _ := filepath.Glob(strings.TrimSuffix(path, ".jsonl") + "/subagents/*.jsonl")
	usage := map[string]map[string]any{}
	for _, p := range append(paths, path) {
		scan(p, func(m map[string]any) {
			msg := sub(m, "message")
			if m["type"] == "assistant" && sub(msg, "usage") != nil {
				id, _ := msg["id"].(string)
				usage[id] = sub(msg, "usage")
			}
		})
	}
	for _, u := range usage {
		hour := num(sub(u, "cache_creation"), "ephemeral_1h_input_tokens")
		total += (num(u, "input_tokens")*2 + hour*4 + (num(u, "cache_creation_input_tokens")-hour)*2.5 +
			num(u, "cache_read_input_tokens")*0.1 + num(u, "output_tokens")*10) / 1e6
	}
	return total
}

// guard enforces the spend stop line across every run recorded in results/.
type guard struct {
	mu   sync.Mutex
	stop float64
	live map[string]bool // transcripts of this process
	why  string
}

func (g *guard) over(path string) string {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.live[path] = true
	if g.why != "" {
		return g.why
	}
	paths := map[string]bool{}
	for p := range g.live {
		paths[p] = true
	}
	old, _ := filepath.Glob(bench + "/results/*.json")
	for _, file := range old {
		var r result
		if data, err := os.ReadFile(file); err == nil && json.Unmarshal(data, &r) == nil {
			for _, s := range r.Sessions {
				if s.Transcript != "" {
					paths[s.Transcript] = true
				}
			}
		}
	}
	total := 0.0
	for p := range paths {
		total += usd(p)
	}
	if total >= g.stop {
		g.why = fmt.Sprintf("stop line: $%.2f", total)
	}
	return g.why
}

var field = func(name string) *regexp.Regexp { return regexp.MustCompile(`(?m)^` + name + `: "?([\w-]+)"?$`) }

func read(path, name string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	head, _, _ := strings.Cut(strings.TrimPrefix(string(data), "---\n"), "\n---\n")
	if found := field(name).FindStringSubmatch(head); found != nil {
		return found[1]
	}
	return ""
}

func gitHead(repo string) string {
	ref, err := os.ReadFile(repo + "/.git/HEAD")
	if err != nil {
		return ""
	}
	name := strings.TrimSpace(strings.TrimPrefix(string(ref), "ref: "))
	sha, _ := os.ReadFile(repo + "/.git/" + name)
	return strings.TrimSpace(string(sha))
}

func runSession(p *nativerunner.Pty, g *guard, job, ticketPath string, minutes int, args []string) (s session) {
	root := filepath.Join(bench, "runs", job)
	repo := root + "/repo"
	id := read(ticketPath, "id")
	s.Ticket = id
	began := time.Now()
	s.Began = began.UTC().Format(time.RFC3339Nano)
	defer func() {
		s.Seconds = time.Since(began).Seconds()
		s.Report = read(ticketPath, "iteration_status")
		s.Head = gitHead(repo)
	}()
	label := job + "-" + id
	started, err := p.Start(agentrunner.StartOptions{Label: label, Epic: "bench", Cwd: repo,
		Kind: harness.Claude, Args: slices.Clone(args), NoAdopt: true,
		Env: []string{"GX_AGENT=claude", "XDG_DATA_HOME=" + root + "/data", "XDG_STATE_HOME=" + root + "/state"}})
	if err != nil {
		s.Error = "start: " + err.Error()
		return s
	}
	defer func() {
		if err := p.Stop(started); err != nil {
			fmt.Println(label, "stop:", err)
		}
	}()
	s.SessionID = started.SessionID
	slug := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-")
	s.Transcript = filepath.Join(os.Getenv("HOME"), ".claude/projects", slug, started.SessionID+".jsonl")
	time.Sleep(3 * time.Second)
	prompt := harness.SkillCommand(string(harness.Claude), "gx-implement", "gx:bench/"+id)
	if err := p.PromptLaunch(context.Background(), started, prompt, nil); err != nil {
		s.Error = "prompt: " + err.Error()
		return s
	}
	changed, size := time.Now(), int64(0)
	var reportedAt time.Time
	for ; ; time.Sleep(3 * time.Second) {
		now := int64(0)
		paths, _ := filepath.Glob(strings.TrimSuffix(s.Transcript, ".jsonl") + "/subagents/*.jsonl")
		for _, path := range append(paths, s.Transcript) {
			if info, err := os.Stat(path); err == nil {
				now += info.Size()
			}
		}
		if now != size {
			changed, size = time.Now(), now
		}
		if why := g.over(s.Transcript); why != "" {
			s.Error = why
			return s
		}
		report := read(ticketPath, "iteration_status")
		if report == "finished" || report == "asking" || report == "blocked" {
			if reportedAt.IsZero() {
				reportedAt = time.Now()
			}
			if ended(s.Transcript) || time.Since(reportedAt) > 90*time.Second {
				return s
			}
		}
		if st, err := p.Status(started); err != nil {
			s.Error = "status: " + err.Error()
			return s
		} else if st.State == agentrunner.StateBlocked {
			s.Error = fmt.Sprintf("blocked: %v %s", st.BlockedKind, st.BlockedReason)
			return s
		}
		// gx check in the foreground or background can be silent for 10 minutes.
		if time.Since(changed) > 15*time.Minute {
			s.Error = "idle without a report"
			return s
		}
		if time.Since(began) > time.Duration(minutes)*time.Minute {
			s.Error = "timeout"
			return s
		}
	}
}

// open is the lowest forked ticket that still waits, claimed as the server would.
func open(issues string) string {
	paths, _ := filepath.Glob(issues + "/*.md")
	for _, path := range paths {
		if read(path, "status") != "open" {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			panic(err)
		}
		data = bytes.Replace(data, []byte("\nstatus: open\n"), []byte("\nstatus: claimed\n"), 1)
		if err := os.WriteFile(path, data, 0o644); err != nil {
			panic(err)
		}
		return path
	}
	return ""
}

func run(p *nativerunner.Pty, g *guard, job string, minutes int, out *os.File) {
	root := filepath.Join(bench, "runs", job)
	store := root + "/data/gx/tickets/gx"
	note, prompt := root+"/launch-note.md", root+"/launch-prompt.md"
	must(os.WriteFile(note, []byte(closeVerbNote+"\n"), 0o644))
	must(os.WriteFile(prompt, []byte(harness.GXLoopPromptWithNote(note)), 0o644))
	args := agent.AgentArgs(agent.AgentClaude, root+"/repo", store, "bench", model, "medium")
	r := result{Job: job, Args: harness.WithPromptFile(args, prompt)}
	save := func() {
		data, err := json.MarshalIndent(r, "", " ")
		must(err)
		must(out.Truncate(0))
		_, err = out.WriteAt(data, 0)
		must(err)
	}
	path := store + "/bench/issues/01-bench.md"
	for path != "" && len(r.Sessions) < maxSessions {
		s := runSession(p, g, job, path, minutes, r.Args)
		r.Sessions = append(r.Sessions, s)
		save()
		fmt.Printf("%s/%s %.0fs report=%q $%.2f %s\n", job, s.Ticket, s.Seconds, s.Report, usd(s.Transcript), s.Error)
		if s.Error != "" || s.Report != "finished" {
			break
		}
		path = open(store + "/bench/issues")
	}
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	// HAZARD: the PTY runner's statusline can run this executable as
	// "claude statusline --agent-dir ...". Without this exit that call starts agents.
	if len(os.Args) > 1 && !strings.HasPrefix(os.Args[1], "-") {
		return
	}
	ids := flag.String("jobs", "", "comma separated job ids, run in this order")
	parallel := flag.Int("parallel", 2, "runs at once, at most 2")
	stop := flag.Float64("stop", 0, "list price stop line of all runs, USD")
	minutes := flag.Int("minutes", 45, "limit of one session")
	flag.Parse()
	if flag.NArg() > 0 || *ids == "" || *stop <= 0 || *parallel < 1 || *parallel > 2 {
		fmt.Println("bad flags")
		os.Exit(2)
	}
	must(os.MkdirAll(bench+"/results", 0o755))
	lock, err := os.OpenFile(bench+"/driver.lock", os.O_CREATE|os.O_RDWR, 0o600)
	must(err)
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		fmt.Println("another driver runs:", err)
		os.Exit(1)
	}
	gx := filepath.Join(os.Getenv("HOME"), "go/bin/gx")
	p := &nativerunner.Pty{Root: bench + "/a", Holder: []string{gx, "agent-holder"},
		Env: []string{"HOME=" + os.Getenv("HOME")}, StartTimeout: 90 * time.Second}
	g := &guard{stop: *stop, live: map[string]bool{}}
	slots := make(chan struct{}, *parallel)
	var wg sync.WaitGroup
	for job := range strings.SplitSeq(*ids, ",") {
		slots <- struct{}{}
		if g.why != "" {
			fmt.Println(job, "not started:", g.why)
			<-slots
			continue
		}
		// One shot: a job is claimed by creating its result file, so no call starts it twice.
		out, err := os.OpenFile(bench+"/results/"+job+".json", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		must(err)
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			defer out.Close()
			run(p, g, job, *minutes, out)
		}()
	}
	wg.Wait()
}
