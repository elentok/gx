package playwrightguard

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The flow cap rises only by the number of new flows a person approved in the
// owning epic's spec ("New e2e flows: N", docs/specs/e2e-cleanup.md). N is read
// from the commit that first added that spec on the branch since the merge-base
// with trunk, so editing N later on the branch counts for nothing. A spec that
// is already on trunk counts too, see trunkApproval. Load the gx-only-e2es
// skill (.claude/skills/gx-only-e2es/SKILL.md) before raising it.

const (
	capFile  = "playwrightguard/budget_test.go"
	specGlob = "docs/specs/*.md"
)

var (
	capLine     = regexp.MustCompile(`(?m)^const maxFlows = (\d+)\s*$`)
	approvedRe  = regexp.MustCompile(`(?m)^New e2e flows: (\d+)\s*$`)
	implSubject = regexp.MustCompile(`(?m)^([\w-]+?)-impl(?:-\d+)?[:/]`)
	trunkRefs   = []string{"main", "origin/main"}
	errNoCapRow = fmt.Errorf("no `const maxFlows = N` line in %s", capFile)
)

type guardVerdict int

const (
	guardPass guardVerdict = iota
	guardFail
	guardSkip
)

func gitOut(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func parseCap(src string) (int, error) {
	m := capLine.FindStringSubmatch(src)
	if m == nil {
		return 0, errNoCapRow
	}
	return strconv.Atoi(m[1])
}

// checkCapRaise compares the flow cap in dir's working tree with the cap at the
// merge-base with trunk and the N approved by the owning epic's spec.
func checkCapRaise(dir string) (guardVerdict, string) {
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
	baseSrc, err := gitOut(dir, "show", base+":"+capFile)
	if err != nil {
		return guardSkip, "no flow cap at the merge-base"
	}
	baseCap, err := parseCap(baseSrc)
	if err != nil {
		return guardFail, err.Error()
	}
	cur, err := os.ReadFile(filepath.Join(dir, capFile))
	if err != nil {
		return guardFail, err.Error()
	}
	curCap, err := parseCap(string(cur))
	if err != nil {
		return guardFail, err.Error()
	}
	raise := curCap - baseCap
	if raise <= 0 {
		return guardPass, ""
	}
	approved, ok := approvedFlows(dir, base)
	if !ok {
		approved, ok = trunkApproval(dir, base)
	}
	if !ok {
		return guardFail, fmt.Sprintf("flow cap raised by %d (%d to %d) but no spec on this branch has a `New e2e flows: N` line. Only a Design can approve new flows; load the gx-only-e2es skill (.claude/skills/gx-only-e2es/SKILL.md)", raise, baseCap, curCap)
	}
	if raise > approved {
		return guardFail, fmt.Sprintf("flow cap raised by %d (%d to %d), the spec approved %d. Leave the cap unchanged and pause the ticket with a question; load the gx-only-e2es skill (.claude/skills/gx-only-e2es/SKILL.md)", raise, baseCap, curCap, approved)
	}
	return guardPass, ""
}

// approvedFlows reads N from the first commit since base that added a spec with
// the approval line, oldest first.
func approvedFlows(dir, base string) (int, bool) {
	out, err := gitOut(dir, "log", "--reverse", "--diff-filter=A", "--name-only", "--format=commit %H", base+"..HEAD", "--", specGlob)
	if err != nil {
		return 0, false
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
			if m := approvedRe.FindStringSubmatch(src); m != nil {
				n, _ := strconv.Atoi(m[1])
				return n, true
			}
		}
	}
	return 0, false
}

// trunkApproval is what is left of the N of a spec that reached trunk with an
// earlier implementation epic of the same Design: then no branch adds the spec
// again. The epic is named by the branch's commit subjects, and what its trunk
// commits already raised the cap by is used up.
func trunkApproval(dir, base string) (int, bool) {
	subjects, err := gitOut(dir, "log", "--format=%s", base+"..HEAD")
	if err != nil {
		return 0, false
	}
	m := implSubject.FindStringSubmatch(subjects)
	if m == nil {
		return 0, false
	}
	slug := m[1]
	spec := strings.Replace(specGlob, "*", slug, 1)
	added, err := gitOut(dir, "log", "--reverse", "--diff-filter=A", "--format=%H", base, "--", spec)
	if err != nil || added == "" {
		return 0, false
	}
	first, _, _ := strings.Cut(added, "\n")
	src, err := gitOut(dir, "show", first+":"+spec)
	if err != nil {
		return 0, false
	}
	n := approvedRe.FindStringSubmatch(src)
	if n == nil {
		return 0, false
	}
	left, _ := strconv.Atoi(n[1])
	log, err := gitOut(dir, "log", "--format=%H %s", base, "--", capFile)
	if err != nil {
		return 0, false
	}
	sameDesign := regexp.MustCompile(`^` + regexp.QuoteMeta(slug) + `-impl(-\d+)?[:/]`)
	for line := range strings.SplitSeq(log, "\n") {
		commit, subject, _ := strings.Cut(line, " ")
		if !sameDesign.MatchString(subject) {
			continue
		}
		after, afterErr := capAt(dir, commit)
		before, beforeErr := capAt(dir, commit+"^")
		if afterErr == nil && beforeErr == nil {
			left -= after - before
		}
	}
	return max(left, 0), true
}

func capAt(dir, rev string) (int, error) {
	src, err := gitOut(dir, "show", rev+":"+capFile)
	if err != nil {
		return 0, err
	}
	return parseCap(src)
}

type tempRepo struct {
	t   *testing.T
	dir string
}

func newTempRepo(t *testing.T, mainCap int) *tempRepo {
	t.Helper()
	r := &tempRepo{t: t, dir: t.TempDir()}
	r.git("init", "-q", "-b", "main")
	r.git("config", "user.name", "t")
	r.git("config", "user.email", "t@example.com")
	r.git("config", "commit.gpgsign", "false")
	r.setCap(mainCap)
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

func (r *tempRepo) setCap(n int) {
	r.write(capFile, fmt.Sprintf("package playwrightguard\n\nconst maxFlows = %d\n", n))
}

func (r *tempRepo) setSpec(name string, n int) {
	r.write("docs/specs/"+name+".md", fmt.Sprintf("# Spec\n\n## New e2e flows\n\nNew e2e flows: %d\n", n))
}

func (r *tempRepo) commit(msg string) {
	r.git("add", "-A")
	r.git("commit", "-q", "-m", msg)
}

// designBranch cuts <name>-design from main with the spec in one commit and
// returns to main.
func (r *tempRepo) designBranch(name string, n int) {
	r.git("switch", "-q", "-c", name+"-design", "main")
	r.setSpec(name, n)
	r.commit("spec")
	r.git("switch", "-q", "main")
}

func (r *tempRepo) sliceBranch(branch, design string) {
	r.git("switch", "-q", "-c", branch, "main")
	r.git("merge", "-q", "--no-ff", "-m", "merge design", design)
}

func TestFlowCapRaiseGuard(t *testing.T) {
	tests := []struct {
		name  string
		setup func(r *tempRepo)
		want  guardVerdict
	}{
		{"raise within N", func(r *tempRepo) {
			r.designBranch("e", 2)
			r.sliceBranch("s1", "e-design")
			r.setCap(12)
		}, guardPass},
		{"raise above N", func(r *tempRepo) {
			r.designBranch("e", 1)
			r.sliceBranch("s1", "e-design")
			r.setCap(12)
		}, guardFail},
		{"raise with no approved line", func(r *tempRepo) {
			r.git("switch", "-q", "-c", "fix", "main")
			r.setCap(11)
		}, guardFail},
		{"raise with a spec lacking the line", func(r *tempRepo) {
			r.git("switch", "-q", "-c", "e-design", "main")
			r.write("docs/specs/e.md", "# Spec\n")
			r.commit("spec")
			r.git("switch", "-q", "-c", "s1", "main")
			r.git("merge", "-q", "--no-ff", "-m", "merge design", "e-design")
			r.setCap(11)
		}, guardFail},
		{"N edited later on the branch", func(r *tempRepo) {
			r.designBranch("e", 0)
			r.sliceBranch("s1", "e-design")
			r.setSpec("e", 1)
			r.setCap(11)
			r.commit("edit N and cap")
		}, guardFail},
		{"first Slice branch, committed raise within N", func(r *tempRepo) {
			r.designBranch("e", 1)
			r.sliceBranch("s1", "e-design")
			r.setCap(11)
			r.commit("raise")
		}, guardPass},
		{"ticket branch forked from epic branch", func(r *tempRepo) {
			r.designBranch("e", 1)
			r.sliceBranch("epic", "e-design")
			r.git("switch", "-q", "-c", "ticket", "epic")
			r.setCap(11)
			r.commit("raise")
		}, guardPass},
		{"ticket branch raise above N", func(r *tempRepo) {
			r.designBranch("e", 1)
			r.sliceBranch("epic", "e-design")
			r.git("switch", "-q", "-c", "ticket", "epic")
			r.setCap(12)
			r.commit("raise")
		}, guardFail},
		{"later Slice branch after trunk moved", func(r *tempRepo) {
			r.designBranch("e", 1)
			r.write("other.txt", "x")
			r.commit("trunk moves on")
			r.sliceBranch("s2", "e-design")
			r.setCap(11)
			r.commit("raise")
		}, guardPass},
		{"unused approval of a spec on trunk", func(r *tempRepo) {
			r.setSpec("e", 1)
			r.commit("e-impl-1: e-impl-1")
			r.git("switch", "-q", "-c", "s2", "main")
			r.setCap(11)
			r.commit("e-impl-2/01: raise")
		}, guardPass},
		{"unused approval of a spec on trunk, squashed branch", func(r *tempRepo) {
			r.setSpec("e", 1)
			r.commit("e-impl-1: e-impl-1")
			r.git("switch", "-q", "-c", "s2", "main")
			r.setCap(11)
			r.commit("e-impl-2: e-impl-2")
		}, guardPass},
		{"used approval of a spec on trunk", func(r *tempRepo) {
			r.setSpec("e", 1)
			r.setCap(11)
			r.commit("e-impl-1: e-impl-1")
			r.git("switch", "-q", "-c", "s2", "main")
			r.setCap(12)
			r.commit("e-impl-2/01: raise")
		}, guardFail},
		{"another epic cannot use a spec on trunk", func(r *tempRepo) {
			r.setSpec("e", 1)
			r.commit("e-impl-1: e-impl-1")
			r.git("switch", "-q", "-c", "other", "main")
			r.setCap(11)
			r.commit("f-impl/01: raise")
		}, guardFail},
		{"lowered cap", func(r *tempRepo) {
			r.git("switch", "-q", "-c", "fix", "main")
			r.setCap(9)
		}, guardPass},
		{"unchanged cap", func(r *tempRepo) {
			r.git("switch", "-q", "-c", "fix", "main")
		}, guardPass},
		{"trunk", func(r *tempRepo) {}, guardPass},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newTempRepo(t, 10)
			tc.setup(r)
			got, msg := checkCapRaise(r.dir)
			if got != tc.want {
				t.Fatalf("verdict = %d (%s), want %d", got, msg, tc.want)
			}
			if got == guardFail && !strings.Contains(msg, "gx-only-e2es") {
				t.Fatalf("failure message must name gx-only-e2es: %s", msg)
			}
		})
	}

	t.Run("no history skips", func(t *testing.T) {
		if got, _ := checkCapRaise(t.TempDir()); got != guardSkip {
			t.Fatalf("verdict = %d, want skip", got)
		}
	})
}
