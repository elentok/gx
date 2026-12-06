package readfake_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/readfake"
)

const waitLimit = 10 * time.Second

var binDir string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "readfake")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binDir = dir
	out, err := exec.Command("go", "build", "-o", dir+string(os.PathSeparator),
		"github.com/elentok/gx/testutil/readfake/cmd/claude",
		"github.com/elentok/gx/testutil/readfake/cmd/codex").CombinedOutput()
	if err != nil {
		fmt.Fprintf(os.Stderr, "build fakes: %v\n%s", err, out)
		os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// The arguments and stdin a limits reading uses.
var (
	readingArgs = map[string][]string{
		"claude": {"-p", "/usage", "--output-format", "stream-json", "--verbose"},
		"codex":  {"app-server"},
	}
	readingStdin = map[string]string{
		"claude": "",
		"codex": `{"id":1,"method":"initialize","params":{}}
{"method":"initialized"}
{"id":2,"method":"account/rateLimits/read"}
`,
	}
)

type rig struct {
	control, log string
}

func newRig(t *testing.T) rig {
	t.Helper()
	dir := t.TempDir()
	return rig{control: filepath.Join(dir, "control.json"), log: filepath.Join(dir, "launches.log")}
}

func (r rig) set(t *testing.T, provider string, p readfake.Provider) {
	t.Helper()
	c := readfake.Control{Claude: p}
	if provider == "codex" {
		c = readfake.Control{Codex: p}
	}
	if err := readfake.WriteControl(r.control, c); err != nil {
		t.Fatal(err)
	}
}

type run struct {
	cmd            *exec.Cmd
	stdout, stderr bytes.Buffer // read only after done
	done           chan struct{}
}

func (r rig) start(t *testing.T, provider, stdin string, args ...string) *run {
	t.Helper()
	p := &run{cmd: exec.Command(filepath.Join(binDir, provider), args...), done: make(chan struct{})}
	p.cmd.Env = []string{readfake.ControlEnv + "=" + r.control, readfake.LaunchLogEnv + "=" + r.log}
	p.cmd.Stdin = strings.NewReader(stdin)
	p.cmd.Stdout, p.cmd.Stderr = &p.stdout, &p.stderr
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer close(p.done)
		_ = p.cmd.Wait()
	}()
	t.Cleanup(func() {
		_ = p.cmd.Process.Kill()
		<-p.done
	})
	return p
}

func (r rig) reading(t *testing.T, provider string) *run {
	t.Helper()
	return r.start(t, provider, readingStdin[provider], readingArgs[provider]...)
}

func (p *run) wait(t *testing.T) int {
	t.Helper()
	select {
	case <-p.done:
		return p.cmd.ProcessState.ExitCode()
	case <-time.After(waitLimit):
		t.Fatalf("%s did not exit", p.cmd.Path)
		return 0
	}
}

func (r rig) launches(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(r.log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func launchLine(provider string, p *run) string {
	return fmt.Sprintf(`{"provider":%q,"pid":%d}`, provider, p.cmd.Process.Pid)
}

type window struct {
	Percent float64
	Minutes int // codex only
}

// reply is what a finished reading printed, with every reset time checked to be
// ahead and then left out.
type reply struct {
	NoReport  bool // claude: no usage_report
	NullLimit bool // claude: rate_limits is null
	ErrorCode int  // codex
	Windows   map[string]window
}

func parseReply(t *testing.T, provider string, out []byte) reply {
	t.Helper()
	if provider == "claude" {
		return parseClaude(t, out)
	}
	return parseCodex(t, out)
}

func parseClaude(t *testing.T, out []byte) reply {
	t.Helper()
	var msg struct {
		Type        string
		UsageReport *struct {
			RateLimits *struct {
				Limits []struct {
					Kind     string
					Percent  float64
					ResetsAt time.Time `json:"resets_at"`
				}
			} `json:"rate_limits"`
		} `json:"usage_report"`
	}
	if err := json.Unmarshal(out, &msg); err != nil || msg.Type != "assistant" {
		t.Fatalf("bad claude output %q: %v", out, err)
	}
	switch {
	case msg.UsageReport == nil:
		return reply{NoReport: true}
	case msg.UsageReport.RateLimits == nil:
		return reply{NullLimit: true}
	case msg.UsageReport.RateLimits.Limits == nil:
		t.Fatalf("claude limits missing: %q", out)
	}
	got := reply{Windows: map[string]window{}}
	for _, l := range msg.UsageReport.RateLimits.Limits {
		if !l.ResetsAt.After(time.Now()) {
			t.Fatalf("reset time not ahead: %q", out)
		}
		got.Windows[l.Kind] = window{Percent: l.Percent}
	}
	return got
}

func parseCodex(t *testing.T, out []byte) reply {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var msg struct {
			ID    int
			Error *struct{ Code int }
			// A window left out is a missing key, not a null one.
			Result struct {
				RateLimits map[string]struct {
					UsedPercent        float64
					WindowDurationMins int
					ResetsAt           int64
				}
			}
		}
		if err := dec.Decode(&msg); err == io.EOF {
			t.Fatalf("no codex reply with id 2: %q", out)
		} else if err != nil {
			t.Fatalf("bad codex output %q: %v", out, err)
		}
		if msg.ID != 2 {
			continue
		}
		if msg.Error != nil {
			return reply{ErrorCode: msg.Error.Code}
		}
		got := reply{Windows: map[string]window{}}
		for name, w := range msg.Result.RateLimits {
			if w.ResetsAt <= time.Now().Unix() {
				t.Fatalf("reset time not ahead: %q", out)
			}
			got.Windows[name] = window{Percent: w.UsedPercent, Minutes: w.WindowDurationMins}
		}
		return got
	}
}

func percent(v float64) *float64 { return &v }

func TestModes(t *testing.T) {
	both := readfake.Provider{Mode: "ok", FiveHour: percent(10), Weekly: percent(20)}
	weeklyOnly := readfake.Provider{Mode: "ok", Weekly: percent(0)}
	cases := []struct {
		name, provider string
		set            readfake.Provider
		want           reply
	}{
		{"claude ok", "claude", both, reply{Windows: map[string]window{"session": {Percent: 10}, "weekly_all": {Percent: 20}}}},
		{"claude weekly only", "claude", weeklyOnly, reply{Windows: map[string]window{"weekly_all": {}}}},
		{"claude no window", "claude", readfake.Provider{Mode: "ok"}, reply{Windows: map[string]window{}}},
		{"claude logged out", "claude", readfake.Provider{Mode: "logged-out"}, reply{NoReport: true}},
		{"claude fetch failed", "claude", readfake.Provider{Mode: "fetch-failed"}, reply{NullLimit: true}},
		{"codex ok", "codex", both, reply{Windows: map[string]window{"primary": {10, 300}, "secondary": {20, 10080}}}},
		{"codex weekly only", "codex", weeklyOnly, reply{Windows: map[string]window{"secondary": {0, 10080}}}},
		{"codex no window", "codex", readfake.Provider{Mode: "ok"}, reply{Windows: map[string]window{}}},
		{"codex logged out", "codex", readfake.Provider{Mode: "logged-out"}, reply{ErrorCode: -32600}},
		{"codex fetch failed", "codex", readfake.Provider{Mode: "fetch-failed"}, reply{ErrorCode: -32603}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			r.set(t, tc.provider, tc.set)
			p := r.reading(t, tc.provider)
			if code := p.wait(t); code != 0 {
				t.Fatalf("exit %d, stderr %s", code, &p.stderr)
			}
			if got := parseReply(t, tc.provider, p.stdout.Bytes()); fmt.Sprint(got) != fmt.Sprint(tc.want) {
				t.Errorf("reply = %+v, want %+v", got, tc.want)
			}
			if got, want := r.launches(t), launchLine(tc.provider, p); len(got) != 1 || got[0] != want {
				t.Errorf("launch log = %q, want one line %s", got, want)
			}
		})
	}
}

func TestGatewayPrintsNoReportAndTheResultText(t *testing.T) {
	const text = "Spend limit: $1.50 / $10.00 spent today (15%)"
	r := newRig(t)
	r.set(t, "claude", readfake.Provider{Mode: readfake.ModeGateway, Text: text})
	p := r.reading(t, "claude")
	if code := p.wait(t); code != 0 {
		t.Fatalf("exit %d, stderr %s", code, &p.stderr)
	}
	dec := json.NewDecoder(bytes.NewReader(p.stdout.Bytes()))
	type claudeLine struct {
		Type        string
		Result      string
		UsageReport json.RawMessage `json:"usage_report"`
	}
	var lines []claudeLine
	for dec.More() {
		var line claudeLine
		if err := dec.Decode(&line); err != nil {
			t.Fatalf("bad claude output %q: %v", p.stdout.Bytes(), err)
		}
		lines = append(lines, line)
	}
	if len(lines) != 2 || lines[0].Type != "assistant" || lines[1].Type != "result" {
		t.Fatalf("lines = %+v, want an assistant line then a result line", lines)
	}
	if lines[0].UsageReport != nil || lines[1].UsageReport != nil {
		t.Errorf("a gateway reading carries a usage_report: %+v", lines)
	}
	if lines[1].Result != text {
		t.Errorf("result = %q, want %q", lines[1].Result, text)
	}
}

func TestEachReadingAppendsToLaunchLog(t *testing.T) {
	r := newRig(t)
	var want []string
	for _, provider := range []string{"claude", "codex"} {
		p := r.reading(t, provider)
		p.wait(t)
		want = append(want, launchLine(provider, p))
	}
	if got := r.launches(t); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("launch log = %q, want %q", got, want)
	}
}

func (r rig) waitLaunch(t *testing.T) {
	t.Helper()
	testutil.WaitFor(t, waitLimit, "the launch log line", func() bool { return len(r.launches(t)) == 1 })
}

func TestHoldAnswersUnderTheNextSetting(t *testing.T) {
	for _, provider := range []string{"claude", "codex"} {
		t.Run(provider, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			r.set(t, provider, readfake.Provider{Mode: "hold"})
			p := r.reading(t, provider)
			r.waitLaunch(t)

			r.set(t, provider, readfake.Provider{Mode: "fetch-failed"})

			p.wait(t)
			got := parseReply(t, provider, p.stdout.Bytes())
			if !got.NullLimit && got.ErrorCode != -32603 {
				t.Errorf("reply = %+v, want a failed fetch", got)
			}
		})
	}
}

func TestHangNeverAnswers(t *testing.T) {
	for _, provider := range []string{"claude", "codex"} {
		t.Run(provider, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			r.set(t, provider, readfake.Provider{Mode: "hang"})
			p := r.reading(t, provider)
			r.waitLaunch(t)

			if err := p.cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatalf("the fake exited on its own: %v", err)
			}
			p.wait(t)

			status := p.cmd.ProcessState.Sys().(syscall.WaitStatus)
			if !status.Signaled() || strings.Contains(p.stdout.String(), `"id":2`) || strings.Contains(p.stdout.String(), "assistant") {
				t.Errorf("want it ended by the signal with no answer; got %s, stdout %q", p.cmd.ProcessState, p.stdout.String())
			}
		})
	}
}

// The server also runs these programs to list models and commands.
func TestOtherUseFailsAndIsNotAReading(t *testing.T) {
	cases := []struct {
		name, provider, stdin string
		args                  []string
	}{
		{"claude other prompt", "claude", "", []string{"-p", "/context"}},
		{"claude no arguments", "claude", "", nil},
		{"codex other subcommand", "codex", "", []string{"exec"}},
		{"codex skills list", "codex", `{"id":1,"method":"initialize"}
{"method":"initialized"}
{"id":2,"method":"skills/list"}
`, []string{"app-server"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := newRig(t)
			p := r.start(t, tc.provider, tc.stdin, tc.args...)
			if code := p.wait(t); code == 0 {
				t.Errorf("exit 0, want a failure")
			}
			if got := r.launches(t); got != nil {
				t.Errorf("launch log = %q, want none", got)
			}
		})
	}
}
