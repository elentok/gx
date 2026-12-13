// Package spendcollect turns agent transcripts into spendstore records.
package spendcollect

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/spendstore"
)

// replayWindow is how soon after a child's first line a row equal to a parent
// row counts as a replay of the parent's history.
const replayWindow = time.Second

// otherGroup is the group of Codex spend until group evidence is read.
const otherGroup = "Other"

type rollout struct {
	path string
	meta codexsession.ChildMeta
}

// FillCodex reads every Codex rollout under home (sessions and archived,
// plain and .zst) into st, one record per model request. Per-file progress is
// kept in st: a file unchanged since its last read is skipped, and a changed
// one is read again, which replaces its records by id.
//
// groups is the evidence: root thread id to the group of the gx session that
// started it. A root it does not name is Other, never guessed from its cwd; a
// child takes its root's stored group. projects sets the project the same way
// (see projectOf); the record's cwd is the root rollout's working folder.
func FillCodex(home string, st *spendstore.Store, loc *time.Location, groups map[string]string, projects ProjectEvidence) error {
	start := time.Now()
	rollouts, unreadable, err := listRollouts(home)
	if err != nil {
		return err
	}
	cov := codexDays{loc: loc, partial: map[string]bool{}}
	var files, records int
	for _, id := range slices.Sorted(maps.Keys(rollouts)) {
		r := rollouts[id]
		info, err := os.Stat(r.path)
		if err != nil {
			return err
		}
		done, ok, err := st.Progress(r.path)
		if err != nil {
			return err
		}
		if ok && done.Size == info.Size() && done.ModTime.Equal(info.ModTime()) {
			continue
		}
		n, started, err := fillRollout(st, rollouts, id, loc, groups, projects)
		if errors.Is(err, errUnreadable) {
			slog.Error("codex rollout unreadable", "path", r.path, "err", err)
			unreadable = append(unreadable, r.path)
			continue
		}
		if err != nil {
			return err
		}
		cov.seen(started)
		files++
		records += n
		err = st.SetProgress(r.path, spendstore.FileProgress{Size: info.Size(), ModTime: info.ModTime(), Offset: int64(n)})
		if err != nil {
			return err
		}
	}
	for _, path := range unreadable {
		cov.touch(path)
	}
	if err := cov.store(st); err != nil {
		return err
	}
	slog.Info("codex spend fill", "files", files, "records", records, "took", time.Since(start))
	return nil
}

// RewriteCodexGroups moves the stored records of each root that groups names
// off Other. A group that came from evidence is never replaced, and a second
// run changes nothing.
func RewriteCodexGroups(st *spendstore.Store, groups map[string]string) error {
	for _, root := range slices.Sorted(maps.Keys(groups)) {
		group := groups[root]
		if group == "" || group == otherGroup {
			continue
		}
		stored, _, ok, err := st.RootGroup(root)
		if err != nil {
			return err
		}
		if !ok || stored != otherGroup {
			continue
		}
		if _, err := st.RewriteGroup(root, group); err != nil {
			return err
		}
	}
	return nil
}

// RewriteCodexProjects sets the project of each root that projects.Roots names
// on its stored records, so evidence that arrives after the records were
// written replaces "" or a checkout guess. A second run changes nothing.
func RewriteCodexProjects(st *spendstore.Store, projects ProjectEvidence) error {
	for _, root := range slices.Sorted(maps.Keys(projects.Roots)) {
		if project := projects.Roots[root]; project != "" {
			if _, err := st.RewriteProject(root, project); err != nil {
				return err
			}
		}
	}
	return nil
}

// ProjectEvidence says which gx project a Codex record belongs to.
type ProjectEvidence struct {
	// Roots maps a root thread id to the gx project of the session that started
	// it. Wins over Checkout.
	Roots map[string]string
	// Checkout returns the gx project whose checkout or worktree holds the
	// working folder, or "" when none does. Nil means no guess.
	Checkout func(cwd string) string
}

// projectOf is the project a new record of root gets: what the store already
// holds for the root (only RewriteCodexProjects changes it), else the evidence,
// else the checkout holding cwd, else "".
func projectOf(st *spendstore.Store, p ProjectEvidence, root, cwd string) (string, error) {
	_, stored, ok, err := st.RootGroup(root)
	if err != nil {
		return "", err
	}
	switch {
	case ok:
		return stored, nil
	case p.Roots[root] != "":
		return p.Roots[root], nil
	case p.Checkout != nil && cwd != "":
		return p.Checkout(cwd), nil
	}
	return "", nil
}

// groupOf is the group a new record of root gets: the evidence, else what the
// store already holds for the root, else Other.
func groupOf(st *spendstore.Store, groups map[string]string, root string) (string, error) {
	if g := groups[root]; g != "" {
		return g, nil
	}
	stored, _, ok, err := st.RootGroup(root)
	if err != nil || !ok {
		return otherGroup, err
	}
	return stored, nil
}

// errUnreadable marks a rollout that could not be read; its days are partial.
var errUnreadable = errors.New("rollout unreadable")

// fillRollout also returns the rollout's first timestamp.
func fillRollout(st *spendstore.Store, rollouts map[string]rollout, id string, loc *time.Location, groups map[string]string, projects ProjectEvidence) (int, time.Time, error) {
	r := rollouts[id]
	rows, err := codexsession.ReadRows(r.path)
	if err != nil {
		return 0, time.Time{}, fmt.Errorf("%w: %w", errUnreadable, err)
	}
	var parent []codexsession.Row
	if r.meta.ParentThreadID != "" {
		if p, ok := rollouts[r.meta.ParentThreadID]; ok {
			parentRows, err := codexsession.ReadRows(p.path)
			if err != nil {
				return 0, time.Time{}, fmt.Errorf("%w: %w", errUnreadable, err)
			}
			parent = parentRows.Rows
		}
	}
	root := rootOf(rollouts, id)
	group, err := groupOf(st, groups, root)
	if err != nil {
		return 0, time.Time{}, err
	}
	cwd := rollouts[root].meta.Cwd
	project, err := projectOf(st, projects, root, cwd)
	if err != nil {
		return 0, time.Time{}, err
	}

	var prev codexsession.Row
	count := 0
	for _, row := range rows.Rows {
		replay := len(parent) > 0 && row.At.Sub(rows.Start) < replayWindow &&
			slices.ContainsFunc(parent, row.Same)
		if replay {
			prev = row
			continue
		}
		req, grew := row.Since(prev)
		prev = row
		if !grew {
			continue
		}
		err := st.Upsert(spendstore.Record{
			ID:      id + "#" + strconv.FormatInt(row.Total.Total, 10),
			Harness: spendstore.HarnessCodex,
			At:      row.At,
			Day:     row.At.In(loc).Format(time.DateOnly),
			Root:    root,
			Project: project,
			Cwd:     cwd,
			Group:   group,
			Model:   req.Model,

			Input:      req.Input,
			Output:     req.Output,
			CacheRead:  req.Cached,
			CacheWrite: req.Written,
			Prompt:     int64(req.Prompt),
			Dollars:    metrics.CodexRequestCost(req),
		})
		if err != nil {
			return 0, time.Time{}, err
		}
		count++
	}
	return count, rows.Start, nil
}

// listRollouts maps each thread id under home to its rollout. Of several files
// of one thread the earlier directory and the plain file win. A rollout whose
// first line cannot be read is returned in unreadable instead of failing the
// listing.
func listRollouts(home string) (map[string]rollout, []string, error) {
	out := map[string]rollout{}
	var unreadable []string
	if home == "" {
		return out, nil, nil
	}
	for _, dir := range []string{"sessions", "archived_sessions"} {
		for _, suffix := range []string{".jsonl", ".jsonl.zst"} {
			err := filepath.WalkDir(filepath.Join(home, dir), func(file string, entry fs.DirEntry, walkErr error) error {
				if walkErr != nil || entry.IsDir() || !strings.HasSuffix(file, suffix) {
					return walkErr
				}
				meta, err := metaOf(file)
				if err != nil || meta.ID == "" {
					slog.Error("codex rollout unreadable", "path", file, "err", err)
					unreadable = append(unreadable, file)
					return nil
				}
				if _, found := out[meta.ID]; !found {
					out[meta.ID] = rollout{path: file, meta: meta}
				}
				return nil
			})
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, nil, err
			}
		}
	}
	return out, unreadable, nil
}

// metas caches a rollout's first-line meta by path: it never changes once
// written, so a repeated listing (the live poll) opens each file only once.
var metas sync.Map // path -> codexsession.ChildMeta

func metaOf(path string) (codexsession.ChildMeta, error) {
	if m, ok := metas.Load(path); ok {
		return m.(codexsession.ChildMeta), nil
	}
	meta, err := codexsession.ReadChildMeta(path)
	if err == nil && meta.ID != "" {
		metas.Store(path, meta)
	}
	return meta, err
}

// rootOf follows id's parents as far as they are known.
func rootOf(rollouts map[string]rollout, id string) string {
	visited := map[string]bool{}
	for !visited[id] {
		visited[id] = true
		parent := rollouts[id].meta.ParentThreadID
		if parent == "" {
			break
		}
		id = parent
	}
	return id
}
