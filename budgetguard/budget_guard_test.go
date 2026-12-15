package budgetguard

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/elentok/gx/git"
	"github.com/elentok/gx/testbudgets"
)

// The per-package test budgets (budgetsFile, read by check/budget.go) rise only
// when a spec added on the branch approves it in a `## Test budgets` section:
// one `<package>: <seconds>, <reason>` line per raised or new override, and a
// `default: <seconds>, <reason>` line for a raised default. The lines are read
// from the commit that added the spec since the merge-base with trunk, so
// editing them later counts for nothing. The file's first write and any
// lowering pass.

const (
	budgetsFile = testbudgets.File
	specGlob    = "docs/specs/*.md"
	defaultKey  = "default"
)

var (
	trunkRefs   = []string{"main", "origin/main"}
	sectionRe   = regexp.MustCompile(`(?m)^## Test budgets\s*$`)
	approvalRe  = regexp.MustCompile(`^(\S+): (\d+(?:\.\d+)?), (\S.*)$`)
	nextHeading = regexp.MustCompile(`(?m)^#{1,2} `)
)

type guardVerdict int

const (
	guardPass guardVerdict = iota
	guardFail
	guardSkip
)

// budgets is the shared leaf type: the check package is not imported, so the
// guard stays a static test.
type budgets = testbudgets.Budgets

func gitOut(dir string, args ...string) (string, error) {
	out, _, err := git.Run(dir, os.Environ(), args...)
	return strings.TrimSpace(out), err
}

// raises lists the keys (default or a package) whose budget rose, with the new
// seconds.
func raises(base, cur budgets) map[string]float64 {
	out := map[string]float64{}
	if cur.Default > base.Default {
		out[defaultKey] = cur.Default
	}
	for pkg, s := range cur.Packages {
		if s > base.For(pkg) {
			out[pkg] = s
		}
	}
	return out
}

// checkBudgetRaise compares the budgets in dir's working tree with those at the
// merge-base with trunk and the lines approved by specs added on the branch.
func checkBudgetRaise(dir string) (guardVerdict, string) {
	if _, err := gitOut(dir, "rev-parse", "--verify", "HEAD"); err != nil {
		return guardSkip, "no git history"
	}
	if shallow, _ := gitOut(dir, "rev-parse", "--is-shallow-repository"); shallow == "true" {
		return guardSkip, "shallow clone: no history to find the merge-base"
	}
	base := ""
	for _, ref := range trunkRefs {
		if b, err := gitOut(dir, "merge-base", "HEAD", ref); err == nil && b != "" {
			base = b
			break
		}
	}
	if base == "" {
		return guardSkip, "no trunk branch (main) to compare against"
	}
	baseSrc, err := gitOut(dir, "show", base+":"+budgetsFile)
	if err != nil {
		return guardPass, "" // first write
	}
	baseB, err := testbudgets.Parse([]byte(baseSrc))
	if err != nil {
		return guardFail, err.Error()
	}
	cur, err := os.ReadFile(filepath.Join(dir, budgetsFile))
	if err != nil {
		return guardPass, "" // removed: nothing raised
	}
	curB, err := testbudgets.Parse(cur)
	if err != nil {
		return guardFail, err.Error()
	}
	raised := raises(baseB, curB)
	if len(raised) == 0 {
		return guardPass, ""
	}
	approved := approvedBudgets(dir, base)
	var bad []string
	for key, s := range raised {
		if got, ok := approved[key]; !ok || got < s {
			bad = append(bad, fmt.Sprintf("%s: %g", key, s))
		}
	}
	if len(bad) == 0 {
		return guardPass, ""
	}
	sort.Strings(bad)
	return guardFail, fmt.Sprintf("%s raised without approval (%s). Add a `## Test budgets` section with a `<package>: <seconds>, <reason>` line (`default: <seconds>, <reason>` for the default) to a spec added on this branch", budgetsFile, strings.Join(bad, ", "))
}

// approvedBudgets reads the `## Test budgets` lines from each spec as the
// commit since base that added it, oldest first. A later line for a key wins.
func approvedBudgets(dir, base string) map[string]float64 {
	approved := map[string]float64{}
	out, err := gitOut(dir, "log", "--reverse", "--diff-filter=A", "--name-only", "--format=commit %H", base+"..HEAD", "--", specGlob)
	if err != nil {
		return approved
	}
	commit := ""
	for line := range strings.SplitSeq(out, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case strings.HasPrefix(line, "commit "):
			commit = strings.TrimPrefix(line, "commit ")
		default:
			src, err := gitOut(dir, "show", commit+":"+line)
			if err != nil {
				continue
			}
			maps.Copy(approved, sectionApprovals(src))
		}
	}
	return approved
}

func sectionApprovals(src string) map[string]float64 {
	out := map[string]float64{}
	loc := sectionRe.FindStringIndex(src)
	if loc == nil {
		return out
	}
	body := src[loc[1]:]
	if n := nextHeading.FindStringIndex(body); n != nil {
		body = body[:n[0]]
	}
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
		if m := approvalRe.FindStringSubmatch(line); m != nil {
			s, _ := strconv.ParseFloat(m[2], 64)
			out[m[1]] = s
		}
	}
	return out
}

type tempRepo struct {
	t   *testing.T
	dir string
}

func newTempRepo(t *testing.T, base *budgets) *tempRepo {
	t.Helper()
	r := &tempRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	r.git("config", "user.name", "t")
	r.git("config", "user.email", "t@example.com")
	r.git("config", "commit.gpgsign", "false")
	r.write("README.md", "x")
	if base != nil {
		r.setBudgets(*base)
	}
	r.commit("base")
	return r
}

func (r *tempRepo) git(args ...string) {
	r.t.Helper()
	if out, err := gitOut(r.dir, args...); err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (r *tempRepo) write(path, content string) {
	r.t.Helper()
	full := filepath.Join(r.dir, path)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *tempRepo) setBudgets(b budgets) {
	r.t.Helper()
	data, err := json.Marshal(b)
	if err != nil {
		r.t.Fatal(err)
	}
	r.write(budgetsFile, string(data))
}

func (r *tempRepo) setSpec(lines ...string) {
	r.write("docs/specs/e.md", "# Spec\n\n## Test budgets\n\n"+strings.Join(lines, "\n")+"\n\n## Other\n")
}

func (r *tempRepo) commit(msg string) {
	r.git("add", "-A")
	r.git("commit", "-q", "-m", msg)
}

// branchWithSpec cuts a branch from main whose first commit adds the spec.
func (r *tempRepo) branchWithSpec(lines ...string) {
	r.git("switch", "-q", "-c", "slice", "main")
	r.setSpec(lines...)
	r.commit("spec")
}

func TestBudgetRaiseGuard(t *testing.T) {
	base := budgets{Default: 10, Packages: map[string]float64{"a/b": 20}}
	with := func(f func(b *budgets)) budgets {
		b := budgets{Default: base.Default, Packages: map[string]float64{"a/b": 20}}
		f(&b)
		return b
	}
	tests := []struct {
		name  string
		base  *budgets
		setup func(r *tempRepo)
		want  guardVerdict
	}{
		{"raised number, no line", &base, func(r *tempRepo) {
			r.git("switch", "-q", "-c", "fix", "main")
			r.setBudgets(with(func(b *budgets) { b.Packages["a/b"] = 30 }))
		}, guardFail},
		{"raised number, line approves", &base, func(r *tempRepo) {
			r.branchWithSpec("a/b: 30, slow fixture")
			r.setBudgets(with(func(b *budgets) { b.Packages["a/b"] = 30 }))
		}, guardPass},
		{"raised number above the approved line", &base, func(r *tempRepo) {
			r.branchWithSpec("a/b: 25, slow fixture")
			r.setBudgets(with(func(b *budgets) { b.Packages["a/b"] = 30 }))
		}, guardFail},
		{"raised default, no line", &base, func(r *tempRepo) {
			r.git("switch", "-q", "-c", "fix", "main")
			r.setBudgets(with(func(b *budgets) { b.Default = 15 }))
		}, guardFail},
		{"raised default, a package line does not approve it", &base, func(r *tempRepo) {
			r.branchWithSpec("a/b: 15, slow fixture")
			r.setBudgets(with(func(b *budgets) { b.Default = 15 }))
		}, guardFail},
		{"raised default, line approves", &base, func(r *tempRepo) {
			r.branchWithSpec("default: 15, bigger machine")
			r.setBudgets(with(func(b *budgets) { b.Default = 15 }))
		}, guardPass},
		{"new override above the default, no line", &base, func(r *tempRepo) {
			r.git("switch", "-q", "-c", "fix", "main")
			r.setBudgets(with(func(b *budgets) { b.Packages["c/d"] = 12 }))
		}, guardFail},
		{"new override above the default, line approves", &base, func(r *tempRepo) {
			r.branchWithSpec("c/d: 12, slow fixture")
			r.setBudgets(with(func(b *budgets) { b.Packages["c/d"] = 12 }))
		}, guardPass},
		{"new override at or below the default", &base, func(r *tempRepo) {
			r.git("switch", "-q", "-c", "fix", "main")
			r.setBudgets(with(func(b *budgets) { b.Packages["c/d"] = 10 }))
		}, guardPass},
		{"first write", nil, func(r *tempRepo) {
			r.git("switch", "-q", "-c", "fix", "main")
			r.setBudgets(base)
		}, guardPass},
		{"lowered number", &base, func(r *tempRepo) {
			r.git("switch", "-q", "-c", "fix", "main")
			r.setBudgets(with(func(b *budgets) { b.Packages["a/b"] = 5 }))
		}, guardPass},
		{"lowered default", &base, func(r *tempRepo) {
			r.git("switch", "-q", "-c", "fix", "main")
			r.setBudgets(with(func(b *budgets) { b.Default = 5 }))
		}, guardPass},
		{"line edited in a later commit", &base, func(r *tempRepo) {
			r.branchWithSpec("a/b: 25, slow fixture")
			r.setSpec("a/b: 30, slow fixture")
			r.setBudgets(with(func(b *budgets) { b.Packages["a/b"] = 30 }))
			r.commit("edit line and budget")
		}, guardFail},
		{"unchanged", &base, func(r *tempRepo) {
			r.git("switch", "-q", "-c", "fix", "main")
		}, guardPass},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newTempRepo(t, tc.base)
			tc.setup(r)
			got, msg := checkBudgetRaise(r.dir)
			if got != tc.want {
				t.Fatalf("verdict = %d (%s), want %d", got, msg, tc.want)
			}
		})
	}

	t.Run("no history skips", func(t *testing.T) {
		if got, _ := checkBudgetRaise(t.TempDir()); got != guardSkip {
			t.Fatalf("verdict = %d, want skip", got)
		}
	})
}

// TestBudgetRaiseGuardOnRepo runs the guard on this checkout.
func TestBudgetRaiseGuardOnRepo(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	switch got, msg := checkBudgetRaise(root); got {
	case guardFail:
		t.Fatal(msg)
	case guardSkip:
		t.Skip(msg)
	}
}
