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

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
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
// inputs: the live groups, the ticket files (session ids), project files, gx
// session metas and conversation records. It does not change when a rollout
// grows.
func codexEvidenceFingerprint(dirs config.Dirs, ticketStore string, groups map[string]string) string {
	f, sum := newFingerprint()
	if ticketStore != "" {
		f.walk(ticketStore, func(p string) bool {
			return strings.HasSuffix(p, ".md") || filepath.Base(p) == "project.json"
		})
	}
	if data, err := dirs.DataDir(); err == nil {
		f.walk(filepath.Join(data, "sessions"), func(p string) bool { return filepath.Base(p) == "meta.json" })
	}
	if dir, err := conversations.DirIn(dirs); err == nil {
		f.walk(dir, func(string) bool { return true })
	}
	for _, id := range slices.Sorted(maps.Keys(groups)) {
		f.str(id + "=" + groups[id])
	}
	return sum()
}
