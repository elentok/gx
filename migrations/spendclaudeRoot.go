package migrations

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets"
)

// claudeRootStepName is a released name once shipped: never rename or reuse it.
const claudeRootStepName = "claude-root-fill"

// claudeRootDoneFile marks the machine-wide fill in the state dir.
const claudeRootDoneFile = "claude-root-done"

// claudeRootChunk is how many rows one update chunk covers; a var so a test can
// lower it.
var claudeRootChunk = 10000

// afterClaudeRoot is a test seam: it runs after the rows are filled, before the
// marker is written.
var afterClaudeRoot func() error

// fillClaudeRoots gives old Claude records with an empty root the session of
// the transcript that wrote their id first (earliest time, then lowest session
// id). The collector leaves a conflicting id empty on purpose; this fill is
// looser on purpose. Only root changes; a record with no transcript stays
// empty. One transcript scan for the whole machine; the marker is written last.
func fillClaudeRoots(e Env) ([]tickets.MigrationChange, error) {
	if e.DryRun || e.StateDir == "" {
		return nil, nil
	}
	marker := filepath.Join(e.StateDir, claudeRootDoneFile)
	if _, err := os.Stat(marker); err == nil {
		return nil, nil
	}
	if err := os.MkdirAll(e.StateDir, 0o755); err != nil {
		return nil, err
	}
	home, err := e.Dirs.Home()
	if err != nil {
		return nil, err
	}
	spend, err := spendstore.Open(filepath.Join(e.StateDir, spendstore.FileName))
	if err != nil {
		return nil, err
	}
	defer spend.Close()

	roots, err := firstClaudeWriters(home)
	if err != nil {
		return nil, err
	}
	if err := spend.FillClaudeRoots(roots, claudeRootChunk); err != nil {
		return nil, err
	}
	if afterClaudeRoot != nil {
		if err := afterClaudeRoot(); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(marker, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644); err != nil {
		return nil, err
	}
	return nil, nil
}

// claudeModelStepName is a released name once shipped: never rename or reuse it.
const claudeModelStepName = "claude-model-fill"

// claudeModelDoneFile marks the machine-wide fill in the state dir.
const claudeModelDoneFile = "claude-model-done"

// fillClaudeModels gives old Claude records with an empty model the model their
// transcript names. Only model changes; a record with no transcript stays
// empty. One transcript scan for the whole machine; the marker is written last.
func fillClaudeModels(e Env) ([]tickets.MigrationChange, error) {
	if e.DryRun || e.StateDir == "" {
		return nil, nil
	}
	marker := filepath.Join(e.StateDir, claudeModelDoneFile)
	if _, err := os.Stat(marker); err == nil {
		return nil, nil
	}
	if err := os.MkdirAll(e.StateDir, 0o755); err != nil {
		return nil, err
	}
	home, err := e.Dirs.Home()
	if err != nil {
		return nil, err
	}
	spend, err := spendstore.Open(filepath.Join(e.StateDir, spendstore.FileName))
	if err != nil {
		return nil, err
	}
	defer spend.Close()

	models := map[string]string{}
	err = walkClaudeResponses(home, func(id string, o metrics.ClaudeObservation) {
		if m := o.Observation.Usage.Model; m != "" {
			models[id] = m
		}
	})
	if err != nil {
		return nil, err
	}
	if err := spend.FillClaudeModels(models, claudeRootChunk); err != nil {
		return nil, err
	}
	return nil, os.WriteFile(marker, []byte(time.Now().UTC().Format(time.RFC3339)+"\n"), 0o644)
}

// firstClaudeWriters maps each stored record id to the session that wrote it
// first across every transcript under home.
func firstClaudeWriters(home string) (map[string]string, error) {
	type first struct {
		at   time.Time
		root string
	}
	best := map[string]first{}
	err := walkClaudeResponses(home, func(id string, o metrics.ClaudeObservation) {
		if len(o.Roots) == 0 {
			return
		}
		cur, seen := best[id]
		at, root := o.Observation.Usage.At, o.Roots[0]
		if !seen || at.Before(cur.at) || (at.Equal(cur.at) && root < cur.root) {
			best[id] = first{at, root}
		}
	})
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(best))
	for id, f := range best {
		out[id] = f.root
	}
	return out, nil
}

// walkClaudeResponses calls fn for every response with a stored record id in
// every transcript under home.
func walkClaudeResponses(home string, fn func(id string, o metrics.ClaudeObservation)) error {
	return filepath.WalkDir(filepath.Join(home, ".claude", "projects"), func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		obs, err := metrics.ClaudeFileObservations(home, path)
		if err != nil {
			return err
		}
		for _, o := range obs {
			u := o.Observation
			if u.RequestID == "" || u.MessageID == "" {
				continue
			}
			fn(u.RequestID+"/"+u.MessageID, o)
		}
		return nil
	})
}
