package scripts_test

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// timingGo stands in for `go`: it logs each timed run as "<side> <number of
// processes running the script>", then runs the body with $side and $n set.
const timingGo = `#!/usr/bin/env bash
case " $* " in *" -count=1 "*) ;; *) exit 0 ;; esac
side=$(cat side)
# Counted with ps, not pgrep: macOS pgrep skips its own ancestors, so it never
# counts the running script. With ps the script always matches, so a count of 0
# is a failed sample: retry, then log "err". The run under load is the third call; its loops start with &
# and may show up late, so wait for the extra processes too.
want=1
if [[ -n ${TIMING_WANT_EXTRA:-} && -f $TIMING_LOG && $(wc -l <"$TIMING_LOG") -ge 2 ]]; then
  first=$(head -1 "$TIMING_LOG" | cut -d' ' -f2)
  [[ $first =~ ^[0-9]+$ ]] && want=$((first + TIMING_WANT_EXTRA))
fi
count=0
for _ in $(seq 50); do
  count=$(ps -axo command | grep -F -- "$TIMING_SCRIPT" | grep -vE '^(/[^ ]*/)?grep ' | wc -l | tr -d ' ')
  [[ $count -ge $want ]] && break
  sleep 0.1
done
[[ $count -ge 1 ]] || count=err
echo "$side $count" >>"$TIMING_LOG"
n=$(grep -c "^$side " "$TIMING_LOG")
`

type timingRun struct {
	repo, script, out string
	calls             []string
	code              int
}

// runTiming runs a copy of the script (its own path, so ps sees only this
// test's processes) in a repo whose base commit and working tree differ in the
// "side" file.
func runTiming(t *testing.T, goBody string, args ...string) timingRun {
	t.Helper()
	return runTimingFlakyPs(t, 0, goBody, args...)
}

// runTimingFlakyPs is runTiming with a ps that prints nothing and exits 1
// for its first emptyCalls calls.
func runTimingFlakyPs(t *testing.T, emptyCalls int, goBody string, args ...string) timingRun {
	t.Helper()
	repo := t.TempDir()
	gitIn(t, repo, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(repo, "side"), "base\n")
	gitIn(t, repo, "add", "-A")
	gitIn(t, repo, "commit", "-q", "-m", "base")
	writeFile(t, filepath.Join(repo, "side"), "epic\n")

	src, err := os.ReadFile("timing.sh")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	script := filepath.Join(bin, "timing.sh")
	writeFile(t, script, string(src))
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(timingGo+goBody), 0o755); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(bin, "calls")
	if emptyCalls > 0 {
		realPs, err := exec.LookPath("ps")
		if err != nil {
			t.Fatal(err)
		}
		counter := filepath.Join(bin, "ps-empty")
		writeFile(t, counter, strconv.Itoa(emptyCalls))
		writeExe(t, filepath.Join(bin, "ps"), `#!/bin/bash
n=$(cat "`+counter+`")
if [ "$n" -gt 0 ]; then
  echo $((n - 1)) >"`+counter+`"
  exit 1
fi
exec "`+realPs+`" "$@"
`)
	}

	cmd := exec.Command("bash", append([]string{script, "./pkg", "main"}, args...)...)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"TMPDIR="+t.TempDir(),
		"TIMING_SCRIPT="+script,
		"TIMING_LOG="+log)
	if i := slices.Index(args, "--load"); i >= 0 && i+1 < len(args) && args[i+1] != "0" {
		cmd.Env = append(cmd.Env, "TIMING_WANT_EXTRA="+args[i+1])
	}
	out, err := cmd.CombinedOutput()
	run := timingRun{repo: repo, script: script, out: string(out)}
	var exitErr *exec.ExitError
	switch {
	case errors.As(err, &exitErr):
		run.code = exitErr.ExitCode()
	case err != nil:
		t.Fatalf("timing script: %v\n%s", err, out)
	}
	logged, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("no timed runs: %v\n%s", err, out)
	}
	run.calls = strings.Split(strings.TrimSpace(string(logged)), "\n")
	return run
}

// row returns the cells of the summary table row that starts with name.
func (r timingRun) row(t *testing.T, name string) []string {
	t.Helper()
	for line := range strings.SplitSeq(r.out, "\n") {
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if strings.HasPrefix(line, "|") && cells[0] == name {
			return cells
		}
	}
	t.Fatalf("no table row %q:\n%s", name, r.out)
	return nil
}

func (r timingRun) assertNoBaseWorktree(t *testing.T) {
	t.Helper()
	if got := gitIn(t, r.repo, "worktree", "list"); strings.Contains(got, "\n") {
		t.Errorf("base worktree left behind:\n%s", got)
	}
}

// Large: runs could stop interleaving so one slow run moves the median, which needs the real script.
func TestTiming_InterleavesRunsAndPrintsMedians(t *testing.T) {
	// One slow epic run lifts a mean past the bound below, but not a median.
	run := runTiming(t, "[[ $side == epic && $n -eq 2 ]] && sleep 1.8\nexit 0\n", "--load", "0")

	if run.code != 0 {
		t.Fatalf("exit %d:\n%s", run.code, run.out)
	}
	var sides []string
	for _, c := range run.calls {
		side, _, _ := strings.Cut(c, " ")
		sides = append(sides, side)
	}
	if got, want := strings.Join(sides, " "), "epic base epic base epic base"; got != want {
		t.Errorf("runs %q, want %q", got, want)
	}
	for _, name := range []string{"epic", "base"} {
		row := run.row(t, name)
		if wall, err := strconv.ParseFloat(row[1], 64); err != nil || wall >= 0.6 {
			t.Errorf("%s wall median %q, want under 0.6s", name, row[1])
		}
		if row[4] != "3/3" {
			t.Errorf("%s passed %q, want 3/3", name, row[4])
		}
		if loads := strings.Fields(row[5]); len(loads) != 3 {
			t.Errorf("%s load averages %q, want one per run", name, row[5])
		}
	}
	if strings.Contains(run.out, "epic under load") {
		t.Errorf("--load 0 still ran under load:\n%s", run.out)
	}
}

func TestTiming_LoadRunStartsAndStopsItsOwnLoops(t *testing.T) {
	assertLoadRun(t, runTiming(t, "exit 0\n", "--runs", "1", "--load", "2"))
}

func TestTiming_LoadRunSurvivesAnEmptyProcessSample(t *testing.T) {
	assertLoadRun(t, runTimingFlakyPs(t, 3, "exit 0\n", "--runs", "1", "--load", "2"))
}

func assertLoadRun(t *testing.T, run timingRun) {
	t.Helper()
	if run.code != 0 {
		t.Fatalf("exit %d:\n%s", run.code, run.out)
	}
	if len(run.calls) != 3 {
		t.Fatalf("calls %q, want epic, base and one run under load", run.calls)
	}
	procs := func(call string) int {
		_, s, _ := strings.Cut(call, " ")
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatalf("call %q: the process sample failed (ps found nothing): %v", call, err)
		}
		return n
	}
	if got := procs(run.calls[2]) - procs(run.calls[0]); got != 2 {
		t.Errorf("run under load saw %d extra processes, want the 2 loops: %q", got, run.calls)
	}
	if row := run.row(t, "epic under load (2 loops)"); row[4] != "1/1" {
		t.Errorf("load row %q", row)
	}
	// pgrep exits 1 when nothing matches.
	if left, _ := exec.Command("pgrep", "-f", run.script).Output(); len(left) != 0 {
		t.Errorf("processes left behind: %s", left)
	}
	run.assertNoBaseWorktree(t)
}

func TestTiming_FailedRunIsReportedAndStillCleansUp(t *testing.T) {
	run := runTiming(t, "[[ $side == base ]] && exit 1\nexit 0\n", "--runs", "1", "--load", "0")

	if run.code != 1 {
		t.Errorf("exit %d, want 1:\n%s", run.code, run.out)
	}
	if row := run.row(t, "base"); row[4] != "0/1" {
		t.Errorf("base passed %q, want 0/1", row[4])
	}
	run.assertNoBaseWorktree(t)
}
