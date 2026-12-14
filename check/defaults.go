package check

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"go/build"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/elentok/gx/brief"
	"github.com/elentok/gx/git"
)

// The gx defaults: what a kind runs when the config has no command for it.
// Each kind is a list of steps; a step whose tool is missing is skipped.

// installNeed is a frozen install a package's tools depend on.
type installNeed struct{ dir, cmd string }

// step is one command of a gx default.
type step struct {
	name    string       // executable that must be installed; empty for brief steps
	dir     string       // working directory
	argv    []string     // arguments of name, or of the brief tool
	brief   brief.Tool   // set when the step runs in-process through brief
	install *installNeed // run first when set
	// listsDrift marks a tool that prints the drifted files and exits 0
	// (gofmt -l, shfmt -l): any output fails the step.
	listsDrift bool
	fileCount  int // trailing files in argv, abbreviated in the log
	// biomeReport is the arguments of a read-only run that names the files of a
	// failed biome format. It is a second run so the log keeps biome's readable
	// output and diff, which its JSON report lacks.
	biomeReport []string
}

type stepResult struct {
	skipped  string // why the step did not run
	failed   bool
	failures []string
	units    []brief.Unit // failures as brief parsed them, for the lines under their names
	causes   []string     // first error line of each failure, as brief.Unit.FirstErrorLine
}

// groups sorts the selected files into the languages the defaults know.
type groups struct {
	shell, python, golang []string
	packages              []*jsPackage
}

// jsPackage is the JS/TS files under one package.json.
type jsPackage struct {
	dir, lockDir string
	files        []string // relative to dir
	lock         *brief.Lockfile
}

var jsExts = []string{".ts", ".tsx", ".js", ".jsx", ".mjs"}

func (r *runner) groups() *groups {
	r.groupsOnce.Do(func() {
		g := &groups{}
		byDir := map[string]*jsPackage{}
		for _, f := range r.files {
			abs := filepath.Join(r.root, f)
			if st, err := os.Stat(abs); err != nil || st.IsDir() {
				continue
			}
			ext := filepath.Ext(f)
			switch {
			case ext == ".sh", ext == "" && hasShellShebang(abs):
				g.shell = append(g.shell, f)
			case ext == ".py":
				g.python = append(g.python, f)
			case ext == ".go":
				g.golang = append(g.golang, f)
			case slices.Contains(jsExts, ext):
				pkgDir := nearestUp(r.root, filepath.Dir(abs), func(d string) bool { return fileExists(filepath.Join(d, "package.json")) })
				if pkgDir == "" {
					continue
				}
				p := byDir[pkgDir]
				if p == nil {
					p = &jsPackage{dir: pkgDir}
					p.lockDir, p.lock = r.findLockfile(pkgDir)
					byDir[pkgDir] = p
					g.packages = append(g.packages, p)
				}
				rel, _ := filepath.Rel(pkgDir, abs)
				p.files = append(p.files, rel)
			}
		}
		r.grp = g
	})
	return r.grp
}

func (r *runner) findLockfile(pkgDir string) (string, *brief.Lockfile) {
	var found *brief.Lockfile
	dir := nearestUp(r.root, pkgDir, func(d string) bool {
		for i, l := range brief.Lockfiles {
			if fileExists(filepath.Join(d, l.File)) {
				found = &brief.Lockfiles[i]
				return true
			}
		}
		return false
	})
	return dir, found
}

// nearestUp returns the first directory from dir up to root (inclusive) for
// which ok holds, or "".
func nearestUp(root, dir string, ok func(string) bool) string {
	for d := dir; ; d = filepath.Dir(d) {
		if ok(d) {
			return d
		}
		if d == root || d == filepath.Dir(d) {
			return ""
		}
	}
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// hasShellShebang reports whether the file starts with `#!` naming sh, bash or
// zsh, directly or through env.
func hasShellShebang(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	buf := make([]byte, 128)
	n, _ := f.Read(buf)
	line, _, _ := strings.Cut(string(buf[:n]), "\n")
	rest, ok := strings.CutPrefix(line, "#!")
	if !ok {
		return false
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return false
	}
	prog := path.Base(fields[0])
	if prog == "env" {
		fields = slices.DeleteFunc(fields[1:], func(s string) bool { return strings.HasPrefix(s, "-") })
		if len(fields) == 0 {
			return false
		}
		prog = path.Base(fields[0])
	}
	return prog == "sh" || prog == "bash" || prog == "zsh"
}

// listed reports whether package.json in dir lists tool as a dependency.
func listed(dir, tool string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return false
	}
	var pj struct {
		Dependencies    map[string]json.RawMessage
		DevDependencies map[string]json.RawMessage `json:"devDependencies"`
	}
	if json.Unmarshal(data, &pj) != nil {
		return false
	}
	_, a := pj.Dependencies[tool]
	_, b := pj.DevDependencies[tool]
	return a || b
}

// defaultSteps lists the steps of kind's gx default and the notes for what it
// leaves out on purpose.
func (r *runner) defaultSteps(kind string) (steps []step, notes []string) {
	if kind == kindGuards {
		return nil, nil
	}
	g := r.groups()
	batched := func(name string, args []string, fs []string, listsDrift bool) {
		for _, batch := range chunkFiles(fs, r.limit) {
			steps = append(steps, step{name: name, dir: r.root, argv: append(slices.Clone(args), batch...), fileCount: len(batch), listsDrift: listsDrift})
		}
	}
	files := func(name string, args []string, fs []string) { batched(name, args, fs, false) }
	driftFiles := func(name string, fs []string) { batched(name, []string{"-l"}, fs, true) }
	goSteps := func(tool brief.Tool, verb string, flags, dirs []string) {
		if len(g.golang) > 0 && len(dirs) == 0 {
			notes = append(notes, "no Go package to "+verb)
		}
		for _, batch := range chunkFiles(dirs, r.limit) {
			steps = append(steps, step{name: "go", dir: r.root, brief: tool, argv: slices.Concat(flags, batch)})
		}
	}
	switch kind {
	case "format":
		if r.mode == ModeFull {
			driftFiles("shfmt", g.shell)
			driftFiles("gofmt", g.golang)
			break
		}
		files("shfmt", []string{"-w"}, g.shell)
		files("gofmt", []string{"-w"}, g.golang)
	case "lint":
		files("shellcheck", nil, g.shell)
		goSteps(brief.GoVet{}, "vet", nil, r.packageDirsWithFiles(goDirs(g.golang), true))
	case "typecheck":
		// basedpyright exits 1 on warnings by default; --level error keeps real errors failing.
		files("basedpyright", []string{"--level", "error"}, g.python)
		files("ty", []string{"check"}, g.python)
		// -o to the null device: go build otherwise writes the binary of a single
		// main package into the repo.
		goSteps(brief.GoBuild{}, "build", []string{"-o", os.DevNull}, r.packageDirsWithFiles(goDirs(g.golang), false))
	case "test":
		if r.affected && r.mode != ModeFull {
			binarySteps, picked, binaryRuns, note := r.affectedGoSteps(kind, goSteps)
			if note == "" {
				steps = append(steps, binarySteps...)
				r.affectedPkgs, r.binaryRuns = picked, binaryRuns
				break
			}
			notes = append(notes, note)
		}
		goSteps(brief.GoTest{}, "test", nil, goDirs(g.golang))
	}
	for _, p := range g.packages {
		js, note := r.jsSteps(kind, p)
		steps = append(steps, js...)
		if note != "" {
			notes = append(notes, note)
		}
	}
	return steps, notes
}

// affectedGoSteps adds the affected packages' go test steps through goSteps and
// returns the binary-tests steps, the picked packages and the binary runs. A
// non-empty note means go list failed: nothing was added and the caller falls
// back to the changed packages.
func (r *runner) affectedGoSteps(kind string, goSteps func(brief.Tool, string, []string, []string)) (binarySteps []step, picked []string, binaryRuns [][]string, note string) {
	tags := r.cfg[kindTest].GoTags
	pkgs, binary, err := affectedGoPackages(r.root, r.childEnv(kind), tags, r.files, r.cfg[kindTest].BinaryTests)
	if err != nil {
		return nil, nil, nil, "affected: " + err.Error() + "; testing the changed packages only"
	}
	for _, p := range mappedPackages(r.cfg[kindTest].AffectedMap, r.files) {
		if !slices.Contains(pkgs, p) {
			pkgs = append(pkgs, p)
		}
	}
	slices.Sort(pkgs)
	var flags []string
	if len(tags) > 0 {
		flags = []string{"-tags", strings.Join(tags, ",")}
	}
	goSteps(brief.GoTest{}, "test", flags, pkgs)
	for _, argv := range binary {
		binarySteps = append(binarySteps, step{name: "go", dir: r.root, brief: brief.GoTest{}, argv: slices.Concat(flags, argv)})
	}
	return binarySteps, pkgs, binary, ""
}

// changesVitestPackage reports whether a changed JS file sits in a package that
// lists vitest: the web default of the affected command (`vitest related`).
func changesVitestPackage(root string, files []string) bool {
	for _, f := range files {
		if !slices.Contains(jsExts, filepath.Ext(f)) {
			continue
		}
		abs := filepath.Join(root, f)
		dir := nearestUp(root, filepath.Dir(abs), func(d string) bool { return fileExists(filepath.Join(d, "package.json")) })
		if dir != "" && (listed(dir, "vitest") || listed(root, "vitest")) {
			return true
		}
	}
	return false
}

func (r *runner) jsSteps(kind string, p *jsPackage) ([]step, string) {
	if p.lock == nil {
		return nil, fmt.Sprintf("%s: no lockfile", r.rel(p.dir))
	}
	var need *installNeed
	if !dirExists(filepath.Join(p.lockDir, "node_modules")) {
		need = &installNeed{dir: p.lockDir, cmd: p.lock.Install}
	}
	has := func(tool string) bool { return listed(p.dir, tool) || listed(p.lockDir, tool) }
	run := func(tool string, args []string, fs []string) (out []step) {
		argv := append(slices.Clone(p.lock.Runner[1:]), tool)
		for _, batch := range chunkFiles(fs, r.limit) {
			out = append(out, step{name: p.lock.Runner[0], dir: p.dir, argv: slices.Concat(argv, args, batch), fileCount: len(batch), install: need})
		}
		return out
	}
	missing := func(what string) string { return r.rel(p.dir) + ": no " + what }
	switch kind {
	case "format":
		full := r.mode == ModeFull
		if has("@biomejs/biome") {
			args := []string{"format", "--write", "--no-errors-on-unmatched"}
			if full {
				args = []string{"format", "--no-errors-on-unmatched"}
			}
			out := run("biome", args, p.files)
			for i := range out {
				files := out[i].argv[len(out[i].argv)-out[i].fileCount:]
				out[i].biomeReport = slices.Concat(p.lock.Runner[1:], []string{"biome", "format", "--no-errors-on-unmatched", "--reporter=json", "--max-diagnostics=none"}, files)
			}
			return out, ""
		}
		if !has("prettier") {
			return nil, missing("biome or prettier")
		}
		if full {
			return run("prettier", []string{"--check"}, p.files), ""
		}
		return run("prettier", []string{"--write"}, p.files), ""
	case "lint":
		if !has("eslint") {
			return nil, missing("eslint")
		}
		return run("eslint", nil, p.files), ""
	case "typecheck":
		if fileExists(filepath.Join(p.dir, "tsconfig.json")) {
			return []step{{dir: p.dir, brief: brief.Tsc{}, argv: []string{"--noEmit"}, install: need}}, ""
		}
	case "test":
		if !has("vitest") {
			return nil, missing("vitest")
		}
		var out []step
		if r.affected && r.mode != ModeFull {
			for _, f := range p.files {
				r.affectedPkgs = append(r.affectedPkgs, filepath.Join(r.rel(p.dir), f))
			}
		}
		for _, batch := range chunkFiles(p.files, r.limit) {
			out = append(out, step{dir: p.dir, brief: brief.Vitest{}, argv: append([]string{"related"}, batch...), install: need})
		}
		return out, ""
	}
	return nil, ""
}

func (r *runner) rel(dir string) string {
	rel, err := filepath.Rel(r.root, dir)
	if err != nil {
		return dir
	}
	return rel
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// goDirs lists the directories to test as go package arguments. Directories go
// ignores (testdata, names starting with _ or .) are left out.
func goDirs(goFiles []string) []string {
	seen := map[string]bool{}
	var dirs []string
	for _, f := range goFiles {
		d := path.Dir(filepath.ToSlash(f))
		ignored := false
		for seg := range strings.SplitSeq(d, "/") {
			if seg == "testdata" || (seg != "." && strings.ContainsAny(seg[:1], "_.")) {
				ignored = true
			}
		}
		if ignored || seen[d] {
			continue
		}
		seen[d] = true
		if d == "." {
			dirs = append(dirs, ".")
		} else {
			dirs = append(dirs, "./"+d)
		}
	}
	sort.Strings(dirs)
	return dirs
}

// packageDirsWithFiles drops the directories where go vet or go build would
// fail for lack of files: build constraints exclude them all, or, unless
// testsCount, only test files are left. Any other load error is kept, so go
// reports it.
func (r *runner) packageDirsWithFiles(dirs []string, testsCount bool) []string {
	return slices.DeleteFunc(dirs, func(d string) bool {
		pkg, err := build.ImportDir(filepath.Join(r.root, d), 0)
		if _, noGo := errors.AsType[*build.NoGoError](err); noGo {
			return true
		}
		return err == nil && !testsCount && len(pkg.GoFiles)+len(pkg.CgoFiles) == 0
	})
}

// chunkFiles splits files into groups whose total length stays under limit,
// like xargs. No files yields no groups.
func chunkFiles(files []string, limit int) [][]string {
	var out [][]string
	var cur []string
	size := 0
	for _, f := range files {
		if len(cur) > 0 && size+len(f)+1 > limit {
			out = append(out, cur)
			cur, size = nil, 0
		}
		cur = append(cur, f)
		size += len(f) + 1
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// announceAffected prints the affected pick to the progress writer, once the
// test kind knows it and before its steps run.
func (r *runner) announceAffected(kind string) {
	if r.progress != nil && kind == kindTest && r.affected && r.mode != ModeFull {
		fmt.Fprintln(r.progress, affectedSummary(true, "", r.affectedPkgs, r.binaryRuns))
	}
}

// runDefault runs kind's gx default into log and sets res.
func (r *runner) runDefault(kind string, log io.Writer, res *KindResult) {
	steps, notes := r.defaultSteps(kind)
	r.announceAffected(kind)
	ran := 0
	for _, s := range steps {
		sr := r.runStep(kind, s, log)
		switch {
		case sr.skipped != "":
			notes = append(notes, sr.skipped)
			continue
		case sr.failed:
			res.Status = StatusFail
			res.Failures = append(res.Failures, sr.failures...)
			res.Unfinished = withUnfinished(res.Unfinished, sr.units)
			res.Causes = append(res.Causes, sr.causes...)
		}
		ran++
	}
	if ran == 0 {
		res.Status = StatusSkip
		if len(notes) == 0 {
			notes = []string{r.noDefaultReason(kind)}
		}
		res.Reason = strings.Join(slices.Compact(notes), "; ")
		return
	}
	res.Notes = append(res.Notes, slices.Compact(notes)...)
}

// noDefaultReason says why no default step of kind applies to the files.
func (r *runner) noDefaultReason(kind string) string {
	if kind == kindGuards {
		return "not configured"
	}
	// A full run of a repo without files.
	if len(r.files) == 0 {
		return "no matching files"
	}
	var exts []string
	for _, f := range r.files {
		ext := path.Ext(f)
		if ext == "" {
			ext = path.Base(f)
		}
		exts = append(exts, ext)
	}
	slices.Sort(exts)
	return fmt.Sprintf("no default for %s files, set a command in %s", strings.Join(slices.Compact(exts), ", "), r.checksIn)
}

func (r *runner) runStep(kind string, s step, log io.Writer) stepResult {
	exe := s.name
	if s.name != "" {
		path, err := brief.LookPath(r.env, s.name)
		if err != nil {
			return stepResult{skipped: s.name + " not installed"}
		}
		exe = path
	}
	if s.install != nil {
		if out, err := r.ensureInstalled(*s.install); err != nil {
			fmt.Fprintf(log, "$ %s (in %s)\n%s%v\n", s.install.cmd, s.install.dir, out, err)
			return stepResult{failed: true}
		}
	}
	if s.brief == nil {
		fmt.Fprintf(log, "$ %s\n", loggedCommand(s))
		cmd := exec.Command(exe, s.argv...)
		cmd.Dir = s.dir
		cmd.Env = r.childEnv(kind)
		if !s.listsDrift {
			cmd.Stdout, cmd.Stderr = log, log
			sr := stepResult{failed: cmd.Run() != nil}
			if sr.failed && s.biomeReport != nil {
				sr.failures = r.biomeDrift(kind, exe, s)
			}
			return sr
		}
		var out bytes.Buffer
		cmd.Stdout, cmd.Stderr = io.MultiWriter(log, &out), log
		failed := cmd.Run() != nil
		sr := stepResult{failed: failed}
		for f := range strings.Lines(out.String()) {
			if f = strings.TrimSpace(f); f != "" {
				sr.failed = true
				sr.failures = append(sr.failures, "needs formatting: "+f)
			}
		}
		return sr
	}
	cDir := r.rel(s.dir)
	if cDir == "." {
		cDir = ""
	}
	fmt.Fprintf(log, "$ %s\n", brief.CommandLine(s.brief.Name(), cDir, s.argv))
	exit, outcome := brief.RunOutcome(s.brief, brief.Options{Dir: s.dir, CDir: cDir, Args: s.argv, DataDir: r.dataDir, StateDir: r.stateDir, Out: log, Env: r.childEnv(kind), CheckRun: r.runID, CheckKind: kind})
	sr := stepResult{failed: exit != brief.ExitPass}
	for _, u := range outcome.Failures {
		sr.failures = append(sr.failures, u.String())
		sr.units = append(sr.units, u)
		sr.causes = append(sr.causes, u.CutFirstLine(u.FirstErrorLine(), filepath.Join(r.runDir, kind+".log")))
	}
	return sr
}

// loggedCommand is s's command line with its files abbreviated: the whole list
// would flood whoever reads the log.
func loggedCommand(s step) string {
	flags := len(s.argv) - s.fileCount
	words := append([]string{s.name}, s.argv[:flags]...)
	return strings.Join(append(words, describeFiles(s.argv[flags:])), " ")
}

// biomeDrift names, repo-relative, the files biome reports for a failed format
// step. Without a readable report it names none; the step has failed already
// and the log holds its output.
func (r *runner) biomeDrift(kind, exe string, s step) (failures []string) {
	cmd := exec.Command(exe, s.biomeReport...)
	cmd.Dir = s.dir
	cmd.Env = r.childEnv(kind)
	// The exit repeats the step's failure; only the report matters.
	out, _ := cmd.CombinedOutput()
	for _, u := range (brief.Biome{}).Parse(out, 0).Failures {
		// Parse puts findings that belong to no file under a "(name)" location.
		if !strings.HasPrefix(u.Location, "(") {
			failures = append(failures, "needs formatting: "+filepath.Join(r.rel(s.dir), u.Location))
		}
	}
	return failures
}

// ensureInstalled runs a frozen install once per directory and run; a later
// caller gets the first result.
func (r *runner) ensureInstalled(n installNeed) (string, error) {
	r.installMu.Lock()
	e, ok := r.installs[n.dir]
	if !ok {
		e = &installEntry{}
		r.installs[n.dir] = e
	}
	r.installMu.Unlock()
	e.once.Do(func() {
		var buf bytes.Buffer
		cmd := exec.Command("sh", "-c", n.cmd)
		cmd.Dir = n.dir
		cmd.Env = r.childEnv("")
		cmd.Stdout, cmd.Stderr = &buf, &buf
		e.err = cmd.Run()
		e.out = buf.String()
	})
	return e.out, e.err
}

// installEntry is one directory's install: the Once makes concurrent callers
// for that directory wait for a single run while other directories proceed.
type installEntry struct {
	once sync.Once
	out  string
	err  error
}

// hashFiles maps each file to the hash of its content; a missing file maps to "".
func hashFiles(root string, files []string) map[string]string {
	h := make(map[string]string, len(files))
	for _, f := range files {
		data, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			continue
		}
		sum := sha256.Sum256(data)
		h[f] = string(sum[:])
	}
	return h
}

// afterFormat stages the files format rewrote in a staged run, so the commit
// holds the formatted files, and notes the rewrite otherwise.
func (r *runner) afterFormat(before map[string]string, res *KindResult) {
	var changed []string
	for f, was := range before {
		if now := hashFiles(r.root, []string{f})[f]; now != was {
			changed = append(changed, f)
		}
	}
	if len(changed) == 0 {
		return
	}
	sort.Strings(changed)
	if r.mode != ModeStaged {
		res.Notes = append(res.Notes, "format changed "+describeFiles(changed)+" in the working tree, nothing staged")
		return
	}
	for _, batch := range chunkFiles(changed, r.limit) {
		if stdout, stderr, err := git.Run(r.root, git.NonInteractiveEnv(), append([]string{"add", "--"}, batch...)...); err != nil {
			res.Status = StatusFail
			res.Tail = []string{"git add: " + firstLine(strings.TrimSpace(stdout+"\n"+stderr))}
			return
		}
	}
	res.Notes = append(res.Notes, "re-staged "+describeFiles(changed)+" that format rewrote")
}

const maxNamedFiles = 10

// describeFiles renders "1 file: a" or "N files: a, b, ... and M more" from
// sorted paths.
func describeFiles(files []string) string {
	noun := "files"
	if len(files) == 1 {
		noun = "file"
	}
	named := files
	more := ""
	if len(files) > maxNamedFiles {
		named = files[:maxNamedFiles]
		more = fmt.Sprintf(" and %d more", len(files)-maxNamedFiles)
	}
	return fmt.Sprintf("%d %s: %s%s", len(files), noun, strings.Join(named, ", "), more)
}
