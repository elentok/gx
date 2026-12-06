package limitsflows

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/testutil"
	"github.com/elentok/gx/testutil/gxfixture/fixturetest"
	"github.com/elentok/gx/testutil/readfake"
)

const readWait = 15 * time.Second

type timed struct {
	*running
	controlFile, launchLog string
}

func startTimed(t *testing.T, flags ...string) *timed {
	t.Helper()
	return startReading(t, "limits-timed", flags...)
}

// startReading starts a scenario that prints the reading fakes' files.
func startReading(t *testing.T, scenario string, flags ...string) *timed {
	t.Helper()
	r := startWith(t, scenario, nil, flags...)
	out := r.Output.LimitsTimed
	if out == nil || out.ControlFile == "" || out.LaunchLog == "" {
		t.Fatalf("output has no limits_timed files: %+v", out)
	}
	f := &timed{running: r, controlFile: out.ControlFile, launchLog: out.LaunchLog}
	// Runs before the fixture's own kill, which was registered first.
	t.Cleanup(func() { f.endFakes(t) })
	return f
}

// endFakes ends held and hung fakes. One already gone, or a pid some other
// program now has, is left alone.
func (f *timed) endFakes(t *testing.T) {
	for _, l := range f.launches(t) {
		cmd, err := exec.Command("ps", "-o", "command=", "-p", strconv.Itoa(l.PID)).Output()
		if err != nil || !strings.Contains(string(cmd), f.Root()) {
			continue
		}
		if err := syscall.Kill(l.PID, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			t.Errorf("end fake %s %d: %v", l.Provider, l.PID, err)
		}
	}
}

func (f *timed) launches(t *testing.T) []readfake.Launch {
	t.Helper()
	data, err := os.ReadFile(f.launchLog)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var out []readfake.Launch
	for line := range strings.Lines(string(data)) {
		var l readfake.Launch
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			t.Fatalf("launch log line %q: %v", line, err)
		}
		out = append(out, l)
	}
	return out
}

func (f *timed) control(t *testing.T, c readfake.Control) {
	t.Helper()
	if err := readfake.WriteControl(f.controlFile, c); err != nil {
		t.Fatal(err)
	}
}

func (f *timed) summary(t *testing.T) wire.UsageSummary {
	t.Helper()
	var sum wire.UsageSummary
	if err := json.Unmarshal([]byte(f.Gx(t, "usage", "summary", "--json")), &sum); err != nil {
		t.Fatal(err)
	}
	return sum
}

// refresh is the result of `usage refresh --json` and the verb's exit code.
func (f *timed) refresh(t *testing.T) (wire.UsageRefreshResult, int) {
	t.Helper()
	out, err := f.TryGx(t, "usage", "refresh", "--json")
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	var res wire.UsageRefreshResult
	if err := json.NewDecoder(strings.NewReader(out)).Decode(&res); err != nil {
		t.Fatalf("refresh output %q: %v", out, err)
	}
	return res, code
}

// rows is a provider's block as "5h/weekly" used percents, "-" for no row,
// with " failed" while the last reading failed.
func rows(u *wire.UsageLimits) string {
	if u == nil {
		return "hidden"
	}
	pct := func(w *wire.UsageLimitWindow) string {
		if w == nil {
			return "-"
		}
		return strconv.FormatFloat(w.UsedPercentage, 'f', -1, 64)
	}
	out := pct(u.FiveHour) + "/" + pct(u.SevenDay)
	if u.Failed {
		out += " failed"
	}
	return out
}

func wantRows(t *testing.T, sum wire.UsageSummary, claude, codex string) {
	t.Helper()
	if got := rows(&sum.Limits); got != claude {
		t.Errorf("claude rows %q, want %q", got, claude)
	}
	if got := rows(sum.Codex); got != codex {
		t.Errorf("codex rows %q, want %q", got, codex)
	}
}

func TestLimitsTimed_ShapesSeedTheSummary(t *testing.T) {
	const claude, codex = "34/81", "20/40"
	for _, tc := range []struct {
		shape         string
		claude, codex string
		// refreshed checks the summary after one reading under the seeded control file.
		refreshed func(t *testing.T, res wire.UsageRefreshResult, sum wire.UsageSummary)
	}{
		{"", claude, codex, func(t *testing.T, _ wire.UsageRefreshResult, sum wire.UsageSummary) {
			wantRows(t, sum, "12/50", "8/25")
		}},
		{"no-number", "-/-", "hidden", func(t *testing.T, res wire.UsageRefreshResult, sum wire.UsageSummary) {
			wantRows(t, sum, "-/-", "hidden")
			if res.Claude.State != wire.UsageRefreshStateFailed || res.Codex.State != wire.UsageRefreshStateFailed {
				t.Errorf("states %q and %q, want both failed", res.Claude.State, res.Codex.State)
			}
		}},
		{"fail-claude", claude, codex, func(t *testing.T, _ wire.UsageRefreshResult, sum wire.UsageSummary) {
			wantRows(t, sum, "34/81 failed", "8/25")
		}},
		{"fail-both", claude, codex, nil},
		{"no-codex", claude, codex, nil},
		{"plus", claude, codex, func(t *testing.T, _ wire.UsageRefreshResult, sum wire.UsageSummary) {
			wantRows(t, sum, "-/50", "-/25")
		}},
		{"hang", claude, codex, nil},
		{"high", claude, codex, func(t *testing.T, _ wire.UsageRefreshResult, sum wire.UsageSummary) {
			wantRows(t, sum, "12/90", "8/25")
		}},
	} {
		t.Run(tc.shape, func(t *testing.T) {
			t.Parallel()
			var flags []string
			if tc.shape != "" {
				flags = []string{"--shape", tc.shape}
			}
			f := startTimed(t, flags...)
			sum := f.summary(t)
			wantRows(t, sum, tc.claude, tc.codex)
			if sum.Reading {
				t.Error("a reading runs at start")
			}
			blocks := []*wire.UsageLimits{&sum.Limits, sum.Codex}
			for _, u := range blocks {
				if u == nil || tc.shape == "no-number" {
					continue
				}
				if age := time.Since(time.Unix(u.ReadAt, 0)); age < 2*time.Minute || age > 3*time.Minute {
					t.Errorf("read %v ago, want 2 minutes", age)
				}
			}
			if w := sum.Limits.FiveHour; w != nil {
				if past := w.ResetsAt < time.Now().Unix(); past != (tc.shape == "plus") {
					t.Errorf("claude 5h reset in the past = %v", past)
				}
			}
			if got := f.launches(t); len(got) != 0 {
				t.Errorf("launches before any request: %+v", got)
			}
			if tc.refreshed != nil {
				res, _ := f.refresh(t)
				tc.refreshed(t, res, f.summary(t))
				// A reading at start would have added two more.
				if got := f.launches(t); len(got) != 2 {
					t.Errorf("launches after one refresh: %+v, want 2", got)
				}
			}
		})
	}
	t.Run("unknown", func(t *testing.T) {
		out, err := exec.Command(fixturetest.FixtureBin, "--gx", fixturetest.GxBin, "--fakeclaude", fixturetest.FakeBin, "--shape", "bogus", "limits-timed").CombinedOutput()
		if err == nil {
			t.Fatal("unknown shape started")
		}
		if want := "fresh, no-number, fail-claude, fail-both, no-codex, plus, hang, high"; !strings.Contains(string(out), want) {
			t.Errorf("error does not list %q:\n%s", want, out)
		}
	})
}

func TestLimitsTimed_ControlFileSteersTheNextReading(t *testing.T) {
	f := startTimed(t)
	pct := func(v float64) *float64 { return &v }

	f.control(t, readfake.Control{Claude: readfake.Provider{Weekly: pct(60)}, Codex: readfake.Provider{FiveHour: pct(7)}})
	f.refresh(t)
	wantRows(t, f.summary(t), "-/60", "7/-")

	f.control(t, readfake.Control{
		Claude: readfake.Provider{Mode: readfake.ModeLoggedOut},
		Codex:  readfake.Provider{Mode: readfake.ModeFetchFailed},
	})
	f.refresh(t)
	wantRows(t, f.summary(t), "-/60 failed", "7/- failed")

	hold := readfake.Provider{Mode: readfake.ModeHold}
	f.control(t, readfake.Control{Claude: hold, Codex: hold})
	before := len(f.launches(t))
	done := make(chan string, 1)
	go func() {
		out, err := f.TryGx(t, "usage", "refresh")
		if err != nil {
			out += err.Error()
		}
		done <- out
	}()
	testutil.WaitFor(t, readWait, "both held fakes", func() bool { return len(f.launches(t)) == before+2 })
	if !f.summary(t).Reading {
		t.Error("summary does not say a reading runs")
	}
	f.control(t, readfake.Control{
		Claude: readfake.Provider{FiveHour: pct(3), Weekly: pct(4)},
		Codex:  readfake.Provider{FiveHour: pct(5), Weekly: pct(6)},
	})
	var out string
	testutil.WaitFor(t, readWait, "the held refresh", func() bool {
		select {
		case out = <-done:
			return true
		default:
			return false
		}
	})
	if want := "claude: 5-hour 3%, weekly 4%\ncodex: 5-hour 5%, weekly 6%\n"; out != want {
		t.Errorf("released refresh printed %q, want %q", out, want)
	}
	wantRows(t, f.summary(t), "3/4", "5/6")
}

func TestLimitsTimed_HangEndsAtTheShortTimeout(t *testing.T) {
	f := startTimed(t, "--shape", "hang")
	began := time.Now()
	res, code := f.refresh(t)
	// Well under the product's own timeout, so only the fixture's can pass.
	if took := time.Since(began); took > 15*time.Second {
		t.Errorf("reading took %v", took)
	}
	if code != 1 || res.Claude.State != wire.UsageRefreshStateFailed || res.Codex.State != wire.UsageRefreshStateFailed {
		t.Errorf("exit %d, states %q and %q, want 1 and both failed", code, res.Claude.State, res.Codex.State)
	}
	wantRows(t, f.summary(t), "34/81 failed", "20/40 failed")
	launches := f.launches(t)
	if len(launches) != 2 {
		t.Fatalf("launches %+v, want 2", launches)
	}
	for _, l := range launches {
		testutil.WaitFor(t, readWait, "the "+l.Provider+" fake to be gone", func() bool {
			return errors.Is(syscall.Kill(l.PID, 0), syscall.ESRCH)
		})
	}
}

func TestLimitsTimed_RefreshVerbExitCodes(t *testing.T) {
	both := startTimed(t, "--shape", "fail-both")
	if _, code := both.refresh(t); code != 1 {
		t.Errorf("fail-both exit %d, want 1", code)
	}
	wantRows(t, both.summary(t), "34/81 failed", "20/40 failed")

	noCodex := startTimed(t, "--shape", "no-codex")
	out := noCodex.Gx(t, "usage", "refresh")
	if want := "codex: skipped\n"; !strings.Contains(out, want) {
		t.Errorf("no-codex refresh printed %q, want %q", out, want)
	}
	wantRows(t, noCodex.summary(t), "12/50", "hidden")
}

func TestLimitsTimed_IntervalFlagReadsAtStart(t *testing.T) {
	f := startTimed(t, "--limits-read-interval", "1s")
	testutil.WaitFor(t, readWait, "a reading without a request", func() bool {
		sum := f.summary(t)
		return rows(&sum.Limits) == "12/50"
	})
	// Without the flag nothing reads at start: ShapesSeedTheSummary counts the launches.
}
