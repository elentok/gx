package brief

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// Lockfile maps a lockfile to the runner and the frozen install of its package
// manager.
type Lockfile struct {
	File    string
	Runner  []string // runs a package's tool, as in `pnpm exec eslint`
	Install string
}

var Lockfiles = []Lockfile{
	{"pnpm-lock.yaml", []string{"pnpm", "exec"}, "pnpm install --frozen-lockfile"},
	{"package-lock.json", []string{"npx"}, "npm ci"},
	{"bun.lock", []string{"bun", "x"}, "bun install --frozen-lockfile"},
	{"bun.lockb", []string{"bun", "x"}, "bun install --frozen-lockfile"},
	{"yarn.lock", []string{"yarn"}, "yarn install --frozen-lockfile"},
}

// findNodeBin walks from dir up to the git root and returns the first
// node_modules/.bin/<tool>, never one from PATH, npx or a runner.
func findNodeBin(dir, tool string) (string, error) {
	root, err := GitRoot(dir)
	if err != nil {
		return "", err
	}
	for d := dir; ; d = filepath.Dir(d) {
		bin := filepath.Join(d, "node_modules", ".bin", tool)
		if st, err := os.Stat(bin); err == nil && !st.IsDir() {
			return bin, nil
		}
		if d == root {
			break
		}
	}
	return "", fmt.Errorf("%s not found in node_modules/.bin; %s", tool, installAdvice(dir, root))
}

// findNodeBinOrSuggest is findNodeBin whose failure points at the packages
// below dir that hold the tool, or, with no lockfile at or above dir, at those
// still to be installed.
func findNodeBinOrSuggest(dir, tool string, args []string) (string, error) {
	bin, err := findNodeBin(dir, tool)
	if err == nil {
		return bin, nil
	}
	root, rootErr := GitRoot(dir)
	if rootErr != nil {
		return "", err
	}
	installed := subPackages(dir, func(p string) bool {
		st, err := os.Stat(filepath.Join(p, "node_modules", ".bin", tool))
		return err == nil && !st.IsDir()
	})
	if len(installed) > 0 {
		var commands []string
		for _, c := range packageCommands(root, installed, tool, args) {
			commands = append(commands, c.command)
		}
		lead := "run"
		if len(commands) > 1 {
			lead = "run one of"
		}
		return "", fmt.Errorf("%s not found in node_modules/.bin; %s:\n%s", tool, lead, strings.Join(commands, "\n"))
	}
	if _, _, ok := findLockfile(dir, root); ok {
		return "", err
	}
	locked := subPackages(dir, func(p string) bool {
		_, _, ok := findLockfile(p, p)
		return ok
	})
	var steps []string
	for _, c := range packageCommands(root, locked, tool, args) {
		l, _, _ := findLockfile(c.pkg, c.pkg)
		steps = append(steps, fmt.Sprintf("run `%s` in %s, then `%s`", l.Install, c.dir, c.command))
	}
	switch len(steps) {
	case 0:
		return "", err
	case 1:
		return "", fmt.Errorf("%s not found in node_modules/.bin; %s", tool, steps[0])
	}
	return "", fmt.Errorf("%s not found in node_modules/.bin; run one of:\n%s", tool, strings.Join(steps, "\n"))
}

// subPackages returns the directories below dir that match, skipping
// node_modules and dot folders.
func subPackages(dir string, match func(string) bool) []string {
	var pkgs []string
	// An unreadable directory only means one suggestion less.
	_ = filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || !e.IsDir() || p == dir {
			return nil
		}
		if e.Name() == "node_modules" || strings.HasPrefix(e.Name(), ".") {
			return filepath.SkipDir
		}
		if match(p) {
			pkgs = append(pkgs, p)
		}
		return nil
	})
	return pkgs
}

type packageCommand struct{ pkg, dir, command string }

// packageCommands builds one command per package of pkgs, or only for those an
// arg points into. -C and the rewritten paths are relative to root and to the
// package.
func packageCommands(root string, pkgs []string, tool string, args []string) []packageCommand {
	// owner is the deepest package an arg points into, and the path inside it.
	owner := func(arg string) (string, string) {
		if strings.HasPrefix(arg, "-") {
			return "", ""
		}
		abs := arg
		if !filepath.IsAbs(abs) {
			abs = filepath.Join(root, arg)
		}
		for _, p := range slices.Backward(pkgs) {
			if rel, err := filepath.Rel(p, abs); err == nil && filepath.IsLocal(rel) {
				return p, rel
			}
		}
		return "", ""
	}
	picked := slices.DeleteFunc(slices.Clone(pkgs), func(p string) bool {
		return !slices.ContainsFunc(args, func(a string) bool { o, _ := owner(a); return o == p })
	})
	if len(picked) == 0 {
		picked = pkgs
	}

	var commands []packageCommand
	for _, p := range picked {
		cDir, err := filepath.Rel(root, p)
		if err != nil {
			continue
		}
		var rewritten []string
		for _, a := range args {
			switch o, rel := owner(a); o {
			case "":
				rewritten = append(rewritten, a)
			case p:
				rewritten = append(rewritten, rel)
			}
		}
		commands = append(commands, packageCommand{p, cDir, CommandLine(tool, cDir, rewritten)})
	}
	return commands
}

func GitRoot(dir string) (string, error) {
	for d := dir; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, ".git")); err == nil {
			return d, nil
		}
		if d == filepath.Dir(d) {
			return "", errors.New("no git root above " + dir)
		}
	}
}

// installAdvice names the install command of the nearest lockfile at or above
// dir. Only a --base run installs.
func installAdvice(dir, root string) string {
	if l, d, ok := findLockfile(dir, root); ok {
		return fmt.Sprintf("run `%s` in %s", l.Install, d)
	}
	return "install the dependencies (no lockfile was found)"
}

func findLockfile(dir, root string) (Lockfile, string, bool) {
	for d := dir; ; d = filepath.Dir(d) {
		for _, l := range Lockfiles {
			if _, err := os.Stat(filepath.Join(d, l.File)); err == nil {
				return l, d, true
			}
		}
		if d == root || d == filepath.Dir(d) {
			return Lockfile{}, "", false
		}
	}
}

type Vitest struct{}

func (Vitest) Name() string { return "vitest" }

// Plan finds the binary, refuses watch mode and runs vitest once with the JSON
// reporter. `related` keeps its place as the subcommand.
func (Vitest) Plan(_ []string, dir string, args []string) (Invocation, error) {
	for _, a := range args {
		if a == "--watch" || a == "-w" || a == "--watch=true" {
			return Invocation{}, errors.New("vitest --watch is not supported; brief runs vitest once")
		}
	}
	bin, err := findNodeBinOrSuggest(dir, "vitest", args)
	if err != nil {
		return Invocation{}, err
	}
	rest, replaced := stripFlag(args, true, "reporter")
	note := ""
	if replaced {
		note = "brief: --reporter replaced with json"
	}
	argv := []string{"run", "--reporter=json"}
	if len(rest) > 0 {
		switch rest[0] {
		case "run":
			rest = rest[1:]
		case "related":
			argv = []string{"related", "--run", "--reporter=json"}
			rest = rest[1:]
		}
	}
	if _, set := stripFlag(rest, true, "maxWorkers"); !set {
		argv = append(argv, "--maxWorkers="+strconv.Itoa(VitestMaxWorkers(runtime.NumCPU())))
	}
	return Invocation{Bin: bin, Argv: append(argv, rest...), Note: note}, nil
}

// VitestMaxWorkers is the default worker cap. Every worker loads its own test
// environment (jsdom is about 150 MB), and several worktrees run vitest at
// once, so vitest's default of cores - 1 workers per run exhausts memory. A
// caller's own --maxWorkers wins.
func VitestMaxWorkers(cores int) int {
	return max(1, min(3, cores/4))
}

// Parse reads the test count and the failing tests from the JSON report, which
// may follow other output. A report that does not decode yields an empty
// Outcome.
func (Vitest) Parse(out []byte, exit int) Outcome {
	i := bytes.Index(out, []byte(`{"numTotalTestSuites"`))
	if i < 0 {
		return Outcome{}
	}
	var rep struct {
		NumTotalTests int
		TestResults   []struct {
			Name             string
			Status           string
			Message          string
			AssertionResults []struct {
				FullName        string
				Status          string
				Duration        *float64 // ms; null for a test that did not run
				FailureMessages []string
			}
		}
	}
	if json.NewDecoder(bytes.NewReader(out[i:])).Decode(&rep) != nil {
		return Outcome{}
	}
	var failures []Unit
	var ran []string
	var durations map[string]int64
	for _, f := range rep.TestResults {
		failed := 0
		for _, a := range f.AssertionResults {
			name := Unit{Location: f.Name, Name: a.FullName}.String()
			ran = append(ran, name)
			if a.Duration != nil {
				if durations == nil {
					durations = map[string]int64{}
				}
				durations[name] = int64(math.Round(*a.Duration))
			}
			if a.Status == "failed" {
				failed++
				failures = append(failures, Unit{Location: f.Name, Name: a.FullName, Text: vitestText(a.FailureMessages)})
			}
		}
		if failed == 0 && f.Status == "failed" {
			// The file failed without a failing test, such as an import error.
			failures = append(failures, Unit{Location: f.Name, Name: f.Name, Text: vitestText([]string{f.Message}), Kind: KindFileFailed})
		}
	}
	unhandled := ""
	if exit != 0 && len(failures) == 0 {
		unhandled = vitestUnhandled(out)
	}
	return Outcome{
		Units:     rep.NumTotalTests,
		Summary:   fmt.Sprintf("%d tests", rep.NumTotalTests),
		Failures:  failures,
		Tests:     ran,
		Unhandled: unhandled,

		TestDurations: durations,
	}
}

var vitestCaughtRe = regexp.MustCompile(`caught (\d+) unhandled errors?`)

// vitestUnhandled reads vitest's "Unhandled Errors" block, which follows the
// JSON report: "N unhandled errors", the first message and its first frame.
func vitestUnhandled(out []byte) string {
	s := string(out)
	i := strings.Index(s, "Unhandled Errors")
	if i < 0 {
		return ""
	}
	s = s[i:]
	count := "unhandled errors"
	if m := vitestCaughtRe.FindStringSubmatch(s); m != nil {
		count = m[1] + " unhandled errors"
		if m[1] == "1" {
			count = "1 unhandled error"
		}
	}
	lines := strings.Split(s, "\n")
	out2 := []string{count}
	start := -1
	for j, l := range lines {
		if j > 0 && strings.Contains(l, "⎯ Unhandled") {
			start = j + 1
			break
		}
	}
	if start < 0 {
		return count
	}
	for _, l := range lines[start:] {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "⎯") {
			break
		}
		if t == "" {
			continue
		}
		out2 = append(out2, l)
		if strings.HasPrefix(t, "❯") {
			break
		}
	}
	return strings.Join(out2, "\n")
}

// vitestText joins failure messages and drops the stack frames, which would
// use up the line limit before the message is read.
func vitestText(msgs []string) string {
	var lines []string
	for _, m := range msgs {
		for _, l := range strings.Split(strings.TrimRight(m, "\n"), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(l), "at ") {
				lines = append(lines, l)
			}
		}
	}
	return strings.Join(lines, "\n")
}

// vitestRerunByFileAbove is the failure count past which the re-run line names
// the failing files: a name filter for each of many tests makes a long line.
const vitestRerunByFileAbove = 5

// vitestValueFlags take their value as the next argument when written without "=".
var vitestValueFlags = []string{"t", "testNamePattern", "project", "config", "c", "root", "r", "dir", "mode", "environment", "pool", "shard", "retry", "testTimeout", "hookTimeout", "exclude", "outputFile", "reporter"}

// RerunArgs drops any test-name filter of the caller and adds an anchored one
// covering all failing tests. `related <files>` is replaced by the files that
// hold the failures, as the changed files may not be the failing ones.
//
// Past vitestRerunByFileAbove failures it generates no name filter: the caller's
// own -t stays, and the failing files replace every file filter and `related`.
func (Vitest) RerunArgs(args []string, failures []Unit) []string {
	var names, files []string
	for _, u := range failures {
		if u.Kind == KindTest {
			names = append(names, regexp.QuoteMeta(u.Name))
			if !slices.Contains(files, u.Location) {
				files = append(files, u.Location)
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	if len(names) > vitestRerunByFileAbove {
		if len(args) > 0 && args[0] == "related" {
			args = args[1:]
		}
		return append(withoutPositionals(args, vitestValueFlags), files...)
	}
	re, _ := stripFlag(args, true, "t", "testNamePattern")
	if len(re) > 0 && re[0] == "related" {
		re = append(withoutPositionals(re[1:], nil), files...)
	}
	return append(re, "-t", "^("+strings.Join(names, "|")+")$")
}

// -t is a regex on the full name, so NarrowArgs anchors it.
func (Vitest) NarrowArgs(args []string, test string) []string {
	re, _ := stripFlag(args, true, "t", "testNamePattern")
	return append(re, "-t", "^"+regexp.QuoteMeta(test)+"$")
}

// nodeTestNameRe splits a node tool's test name: its location is a file, so it
// ends at the extension.
var nodeTestNameRe = regexp.MustCompile(`^(.*?\.[cm]?[jt]sx?)\.(.+)$`)

func (Vitest) SplitTestName(name string) (string, string) { return splitByRe(nodeTestNameRe, name) }

var vitestFileMarkers = []string{".test.", ".spec."}

func (Vitest) prepareBase(o Options) error { return installDeps(o.Dir, o) }

func (Vitest) MissingOnBase(callerDir, baseDir string, args []string) ([]string, bool) {
	return missingFiles(callerDir, baseDir, testFileArgs(args, vitestFileMarkers...), "")
}

func (Vitest) ArgNames(args []string) []string {
	return nodeArgNames(args, vitestFileMarkers, "-t", "--testNamePattern")
}

func (Vitest) FailedNames(failures []Unit) []string { return nodeFailedNames(failures) }

type Tsc struct{ noRerun }

func (Tsc) Name() string { return "tsc" }

func (Tsc) Plan(_ []string, dir string, args []string) (Invocation, error) {
	bin, err := findNodeBinOrSuggest(dir, "tsc", args)
	if err != nil {
		return Invocation{}, err
	}
	config := filepath.Join(dir, "tsconfig.json")
	if i := slices.IndexFunc(args, func(a string) bool { return a == "-p" || a == "--project" }); i >= 0 && i+1 < len(args) {
		config = args[i+1]
		if !filepath.IsAbs(config) {
			config = filepath.Join(dir, config)
		}
	}
	if st, err := os.Stat(config); err == nil && st.IsDir() {
		config = filepath.Join(config, "tsconfig.json")
	}
	if _, err := os.Stat(config); err != nil {
		return Invocation{}, fmt.Errorf("no tsconfig found at %s", config)
	}
	return Invocation{Bin: bin, Argv: append([]string{"--pretty", "false"}, args...)}, nil
}

var tscDiagnostic = regexp.MustCompile(`^(.+?)(\(\d+,\d+\): (?:error|warning) TS\d+: .*)$`)

// tscGlobalDiagnostic matches diagnostics that belong to no file, such as a
// compiler option error. They are reported as one unit at tscGlobalLocation.
var tscGlobalDiagnostic = regexp.MustCompile(`^(?:error|warning) TS\d+: `)

const tscGlobalLocation = "(global)"

// fileErrors collects the tsc diagnostics of one file.
type fileErrors struct {
	file   string
	errors int
	lines  []string
}

// Parse treats a clean exit as a pass. Otherwise it groups the diagnostics by
// file, in order of first appearance; indented lines continue the one above.
func (Tsc) Parse(out []byte, exit int) Outcome {
	if exit == 0 {
		return Outcome{Units: 1, Summary: "no type errors"}
	}
	var files []*fileErrors
	byFile := map[string]*fileErrors{}
	var cur *fileErrors
	for _, l := range strings.Split(string(out), "\n") {
		l = strings.TrimRight(l, "\r")
		file, text := "", ""
		if m := tscDiagnostic.FindStringSubmatch(l); m != nil {
			file, text = m[1], m[2]
		} else if tscGlobalDiagnostic.MatchString(l) {
			file, text = tscGlobalLocation, l
		}
		if file != "" {
			f := byFile[file]
			if f == nil {
				f = &fileErrors{file: file}
				byFile[file] = f
				files = append(files, f)
			}
			f.errors++
			f.lines = append(f.lines, text)
			cur = f
		} else if cur != nil && strings.HasPrefix(l, " ") {
			cur.lines = append(cur.lines, l)
		} else {
			cur = nil
		}
	}
	var failures []Unit
	for _, f := range files {
		name := fmt.Sprintf("%d errors", f.errors)
		if f.errors == 1 {
			name = "1 error"
		}
		failures = append(failures, Unit{Location: f.file, Name: name, Text: strings.Join(f.lines, "\n"), Finding: true})
	}
	return Outcome{Failures: failures}
}

// Biome wraps `biome lint`. It exits 0 for a warning or an info, so the parsed
// JSON report decides the verdict.
type Biome struct{ noRerun }

func (Biome) Name() string { return "biome" }

func (Biome) Plan(_ []string, dir string, args []string) (Invocation, error) {
	bin, err := findNodeBinOrSuggest(dir, "biome", args)
	if err != nil {
		return Invocation{}, err
	}
	argv := append([]string{"lint", "--reporter=json", "--diagnostic-level=info", "--max-diagnostics=none"}, args...)
	return Invocation{Bin: bin, Argv: argv}, nil
}

// Parse finds the JSON line (a stderr notice may surround it) and groups the
// diagnostics by file. Any diagnostic, hidden one or missing report fails.
func (Biome) Parse(out []byte, _ int) Outcome {
	var rep struct {
		Summary     struct{ DiagnosticsNotPrinted int }
		Diagnostics []struct {
			Severity string
			Message  string
			Category string
			Location struct {
				Path  any
				Start struct{ Line, Column int }
			}
		}
	}
	found := false
	for l := range strings.SplitSeq(string(out), "\n") {
		if strings.HasPrefix(l, `{"summary"`) && json.Unmarshal([]byte(l), &rep) == nil {
			found = true
			break
		}
	}
	if !found {
		return Outcome{Failures: []Unit{{Location: "(biome)", Name: "no report", Text: "no JSON report in the output:\n" + strings.TrimSpace(string(out))}}}
	}
	var files []*fileErrors
	byFile := map[string]*fileErrors{}
	for _, d := range rep.Diagnostics {
		file := "(global)"
		switch p := d.Location.Path.(type) {
		case string:
			file = p
		case map[string]any:
			if s, ok := p["file"].(string); ok {
				file = s
			}
		}
		f := byFile[file]
		if f == nil {
			f = &fileErrors{file: file}
			byFile[file] = f
			files = append(files, f)
		}
		f.errors++
		f.lines = append(f.lines, fmt.Sprintf("%d:%d %s %s", d.Location.Start.Line, d.Location.Start.Column, d.Category, d.Message))
	}
	var failures []Unit
	for _, f := range files {
		name := fmt.Sprintf("%d findings", f.errors)
		if f.errors == 1 {
			name = "1 finding"
		}
		failures = append(failures, Unit{Location: f.file, Name: name, Text: strings.Join(f.lines, "\n"), Finding: true})
	}
	if n := rep.Summary.DiagnosticsNotPrinted; n > 0 {
		failures = append(failures, Unit{Location: "(biome)", Name: "hidden findings", Text: fmt.Sprintf("%d diagnostics were not printed", n)})
	}
	if len(failures) == 0 {
		return Outcome{Units: 1, Summary: "no findings"}
	}
	return Outcome{Failures: failures}
}

// ExitFromOutcome makes a finding fail the run: biome exits 0 on one, so the
// parsed report alone decides.
func (Biome) ExitFromOutcome(exit int, o Outcome) int {
	if exit == 0 && len(o.Failures) > 0 {
		return ExitFail
	}
	return exit
}
