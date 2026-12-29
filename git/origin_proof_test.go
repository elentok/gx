package git

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// pushedBranch returns a clone whose "feat" is at tip on both sides.
func pushedBranch(t *testing.T) (local, remote, tip string) {
	t.Helper()
	local, remote = setupLocalAndBareRemote(t)
	gitOut(t, local, "switch", "-c", "feat")
	tip = emptyCommit(t, local, "feat work")
	gitOut(t, local, "push", "origin", "feat")
	return local, remote, tip
}

// unrelated is a local commit on top of feat's parent, so it does not hold feat.
func unrelated(t *testing.T, local string) string {
	t.Helper()
	return gitOut(t, local, "commit-tree", "-p", "feat~1", "-m", "other", "feat^{tree}")
}

func prove(local string) OriginProof {
	return ReadOriginProof(Repo{Root: local}, OriginProofTimeout)
}

func TestOriginProof_ProvesABranchAtTheSameTip(t *testing.T) {
	t.Parallel()
	local, _, tip := pushedBranch(t)
	if !prove(local).ProvesBranch("feat", tip) {
		t.Error("ProvesBranch = false, want true")
	}
}

func TestOriginProof_ProvesABranchWhoseOriginTipDescendsFromIt(t *testing.T) {
	t.Parallel()
	local, _, tip := pushedBranch(t)
	emptyCommit(t, local, "more")
	gitOut(t, local, "push", "origin", "feat")
	gitOut(t, local, "reset", "--hard", tip)
	if !prove(local).ProvesBranch("feat", tip) {
		t.Error("ProvesBranch = false, want true")
	}
}

func TestOriginProof_DoesNotProveABranch(t *testing.T) {
	t.Parallel()
	// Each setup returns the branch name to ask about, at feat's local tip.
	cases := []struct {
		name  string
		setup func(t *testing.T, local, remote string) (branch string)
	}{
		{"absent on origin", func(t *testing.T, local, _ string) string {
			gitOut(t, local, "push", "origin", "--delete", "feat")
			return "feat"
		}},
		{"force-pushed on origin", func(t *testing.T, local, _ string) string {
			gitOut(t, local, "push", "-f", "origin", unrelated(t, local)+":refs/heads/feat")
			return "feat"
		}},
		{"origin tip not in the local repo", func(t *testing.T, _, remote string) string {
			only := gitOut(t, remote, "-c", "user.name=t", "-c", "user.email=t@t", "commit-tree", "-p", "feat", "-m", "remote only", "feat^{tree}")
			gitOut(t, remote, "update-ref", "refs/heads/feat", only)
			return "feat"
		}},
		{"unreachable origin", func(t *testing.T, local, remote string) string {
			gitOut(t, local, "remote", "set-url", "origin", remote+".gone")
			return "feat"
		}},
		{"no origin remote, only a folder of that name", func(t *testing.T, local, remote string) string {
			gitOut(t, local, "remote", "remove", "origin")
			if err := os.Symlink(remote, filepath.Join(local, "origin")); err != nil {
				t.Fatal(err)
			}
			return "feat"
		}},
		{"attic branch", func(t *testing.T, local, _ string) string {
			gitOut(t, local, "push", "origin", "feat:refs/heads/ralph-loop/attic/feat")
			return "ralph-loop/attic/feat"
		}},
		{"replace ref that fakes ancestry", func(t *testing.T, local, _ string) string {
			other := unrelated(t, local)
			gitOut(t, local, "push", "-f", "origin", other+":refs/heads/feat")
			fake := gitOut(t, local, "commit-tree", "-p", "feat", "-m", "fake", "feat^{tree}")
			gitOut(t, local, "replace", other, fake)
			return "feat"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			local, remote, tip := pushedBranch(t)
			branch := tc.setup(t, local, remote)
			if prove(local).ProvesBranch(branch, tip) {
				t.Errorf("ProvesBranch(%q) = true, want false", branch)
			}
		})
	}
}

func TestOriginProof_ProvesADetachedCommitAtOrBelowAnOriginBranch(t *testing.T) {
	t.Parallel()
	local, _, tip := pushedBranch(t)
	proof := prove(local)
	if !proof.ProvesCommit(tip) {
		t.Error("ProvesCommit(the tip) = false, want true")
	}
	if !proof.ProvesCommit(gitOut(t, local, "rev-parse", "feat~1")) {
		t.Error("ProvesCommit(below the tip) = false, want true")
	}
}

func TestOriginProof_DoesNotProveADetachedCommitNoOriginBranchHolds(t *testing.T) {
	t.Parallel()
	local, _, _ := pushedBranch(t)
	onlyHere := unrelated(t, local)
	inAttic := gitOut(t, local, "commit-tree", "-p", "feat", "-m", "set aside", "feat^{tree}")
	gitOut(t, local, "push", "origin", inAttic+":refs/heads/ralph-loop/attic/x")
	proof := prove(local)
	if proof.ProvesCommit(onlyHere) {
		t.Error("ProvesCommit(a local only commit) = true, want false")
	}
	if proof.ProvesCommit(inAttic) {
		t.Error("ProvesCommit(held by an attic branch only) = true, want false")
	}
}

func TestOriginProof_ProvesNothingWhenOriginNeverAnswers(t *testing.T) {
	t.Parallel()
	local, _, tip := pushedBranch(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// Closing the listener resets the connections the kernel queued and nobody
	// accepted.
	t.Cleanup(func() { listener.Close() })
	gitOut(t, local, "remote", "set-url", "origin", "http://"+listener.Addr().String()+"/repo.git")

	if ReadOriginProof(Repo{Root: local}, 200*time.Millisecond).ProvesBranch("feat", tip) {
		t.Error("ProvesBranch = true, want false")
	}
}

func TestOriginProof_AsksOnceForManyBranchesAndNeverPrompts(t *testing.T) {
	local, remote, tip := pushedBranch(t)
	gitOut(t, local, "push", "origin", "feat:refs/heads/second")
	log := filepath.Join(t.TempDir(), "ssh.log")
	ssh := filepath.Join(t.TempDir(), "ssh")
	script := "#!/bin/sh\n" +
		`echo "call prompt=$GIT_TERMINAL_PROMPT askpass=${GIT_ASKPASS-unset} args=$*" >>'` + log + "'\n" +
		`for last; do :; done; eval "$last"` + "\n"
	if err := os.WriteFile(ssh, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_SSH_COMMAND", ssh)
	t.Setenv("GIT_SSH_VARIANT", "ssh")
	t.Setenv("GIT_ASKPASS", "/bin/false")
	gitOut(t, local, "remote", "set-url", "origin", "host:"+remote)

	proof := prove(local)
	if !proof.ProvesBranch("feat", tip) || !proof.ProvesBranch("second", tip) {
		t.Error("ProvesBranch = false, want true for both")
	}
	got, _ := os.ReadFile(log)
	calls := strings.Split(strings.TrimSpace(string(got)), "\n")
	if len(calls) != 1 || !strings.Contains(calls[0], "prompt=0 askpass= args=-o BatchMode=yes") {
		t.Errorf("ssh calls = %q, want one with no prompt, an empty askpass and BatchMode", got)
	}
}
