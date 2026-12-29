package git

import (
	"context"
	"os"
	"strings"
	"time"

	"github.com/elentok/gx/git/internal/run"
)

// OriginProofTimeout bounds the one ls-remote of a proof.
const OriginProofTimeout = 10 * time.Second

// atticPrefix marks work set aside, which is never proof that it is safe
// elsewhere.
const atticPrefix = "ralph-loop/attic/"

// OriginProof is what origin's branches held when it was read, so one read
// answers for every branch of a project. The zero value proves nothing.
type OriginProof struct {
	root  string
	heads map[string]string // branch name to origin's commit id
}

// ReadOriginProof asks origin for its branches. It never prompts, and any
// failure, the timeout included, gives a proof of nothing.
func ReadOriginProof(repo Repo, timeout time.Duration) OriginProof {
	// Without the remote, ls-remote would read "origin" as a folder path.
	if run.AllowFail(repo.Root, []string{"config", "--get", "remote.origin.url"}) == "" {
		return OriginProof{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, _, err := run.RunWith(repo.Root, originProofEnv(), run.RunOptions{Context: ctx}, "ls-remote", "--heads", "origin")
	if err != nil {
		return OriginProof{}
	}
	proof := OriginProof{root: repo.Root, heads: map[string]string{}}
	for line := range strings.SplitSeq(out, "\n") {
		id, ref, ok := strings.Cut(line, "\t")
		name := strings.TrimPrefix(ref, "refs/heads/")
		if ok && !strings.HasPrefix(name, atticPrefix) {
			proof.heads[name] = id
		}
	}
	return proof
}

// originProofEnv keeps credential helpers and turns every prompt off. An empty
// GIT_ASKPASS also stops git falling back to core.askPass and SSH_ASKPASS.
func originProofEnv() []string {
	env := append(run.NonInteractiveEnv(), "GIT_ASKPASS=")
	if ssh := os.Getenv("GIT_SSH_COMMAND"); ssh != "" {
		env = append(env, "GIT_SSH_COMMAND="+ssh+" -o BatchMode=yes")
	}
	return env
}

// Reached reports whether origin answered, which tells "origin does not hold it"
// from "nobody knows".
func (p OriginProof) Reached() bool { return p.heads != nil }

// ProvesBranch reports whether origin's branch of this name is at tip or at a
// descendant of it.
func (p OriginProof) ProvesBranch(name, tip string) bool {
	head, ok := p.heads[name]
	return ok && p.holds(head, tip)
}

// ProvesCommit reports whether any origin branch is at commit or above it.
func (p OriginProof) ProvesCommit(commit string) bool {
	for _, head := range p.heads {
		if p.holds(head, commit) {
			return true
		}
	}
	return false
}

// holds is false for a head that is not in the local repo, since git then
// cannot show the ancestry. A replace ref can fake it, so they are ignored.
func (p OriginProof) holds(head, commit string) bool {
	if head == commit {
		return true
	}
	_, _, err := run.Exec(p.root, []string{"--no-replace-objects", "merge-base", "--is-ancestor", commit, head})
	return err == nil
}
