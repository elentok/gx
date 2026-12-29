package limits

import (
	"hash"
	"hash/fnv"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/elentok/gx/spendcollect"
)

// fingerprint hashes what the spend collection reads, by stat only: path, size
// and mtime of each file, never its content. Equal fingerprints mean no file
// the collection would read has changed since the last successful tick.
type fingerprint struct{ h hash.Hash64 }

func newFingerprint() (*fingerprint, func() string) {
	h := fnv.New64a()
	return &fingerprint{h: h}, func() string { return strconv.FormatUint(h.Sum64(), 16) }
}

func (f *fingerprint) str(s string) { _, _ = f.h.Write([]byte(s + "\x00")) }

// walk adds the files under root that keep accepts. A missing root adds nothing.
func (f *fingerprint) walk(root string, keep func(path string) bool) {
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !keep(path) {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			f.str(path + "|" + strconv.FormatInt(fi.Size(), 10) + "|" + strconv.FormatInt(fi.ModTime().UnixNano(), 10))
		}
		return nil
	})
}

// claudeFingerprint covers the transcripts the Claude collection reads.
func claudeFingerprint(home string) string {
	f, sum := newFingerprint()
	f.walk(filepath.Join(home, ".claude", "projects"), func(p string) bool { return strings.HasSuffix(p, ".jsonl") })
	return sum()
}

// codexRolloutFingerprint is the rollout part of the Codex collection's inputs:
// the rollouts under sessions and archived_sessions of the Codex home. It
// changes whenever a live rollout grows.
func codexRolloutFingerprint(codexHome string) string {
	f, sum := newFingerprint()
	rollout := func(p string) bool { return strings.HasSuffix(p, ".jsonl") || strings.HasSuffix(p, ".jsonl.zst") }
	for _, d := range []string{"sessions", "archived_sessions"} {
		f.walk(filepath.Join(codexHome, d), rollout)
	}
	return sum()
}

// codexEvidenceFingerprint is the attribution part of the Codex collection's
// inputs: the signature of what is read from the ticket stores, and the live
// groups. It does not change when a rollout grows.
func codexEvidenceFingerprint(stores string, groups map[string]string) string {
	f, sum := newFingerprint()
	f.str(stores)
	for _, id := range slices.Sorted(maps.Keys(groups)) {
		f.str(id + "=" + groups[id])
	}
	return sum()
}

// codexEvidence is the gx attribution of the Codex rollouts, with the signature
// of the inputs it was read from.
type codexEvidence struct {
	sig      string
	groups   map[string]string
	projects spendcollect.ProjectEvidence
}

// codexEvidenceCache holds the last committed Codex evidence. The zero value
// works: no signature is empty, so the first Refresh builds.
type codexEvidenceCache struct{ committed codexEvidence }

// Refresh returns the evidence for sig and whether it differs from the committed
// one. A nil build means there is no ticket store. The result is not remembered
// until Commit, so a tick that fails to store it builds again.
func (c *codexEvidenceCache) Refresh(sig string, live map[string]string, build func() (map[string]string, spendcollect.ProjectEvidence)) (codexEvidence, bool) {
	if c.committed.sig == sig {
		return c.committed, false
	}
	ev := codexEvidence{sig: sig, groups: map[string]string{}}
	if build != nil {
		ev.groups, ev.projects = build()
	}
	// Live groups win: they are the session's launch as it runs now.
	maps.Copy(ev.groups, live)
	return ev, true
}

// Commit remembers ev as stored.
func (c *codexEvidenceCache) Commit(ev codexEvidence) {
	c.committed = ev
}
