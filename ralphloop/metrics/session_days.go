package metrics

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/elentok/gx/transcript"
)

// Lineage says how well a response's root conversation is established.
type Lineage string

const (
	// LineageRoot is exactly one root, from every copy's evidence.
	LineageRoot Lineage = ""
	// LineageMissing is no copy pointing at a root.
	LineageMissing Lineage = "missing"
	// LineageConflicting is copies pointing at different roots.
	LineageConflicting Lineage = "conflicting"
)

// SessionDay is the tokens and dollars one Claude root conversation used on one
// local day. A response whose root could not be established has no SessionID:
// it is summed by Lineage and the candidate Roots instead.
type SessionDay struct {
	SessionID string
	// Day is the local calendar day, formatted "2006-01-02".
	Day    string
	Tokens int
	Cost   float64
	// Lineage is LineageRoot when SessionID names the root.
	Lineage Lineage
	// Roots are the conflicting candidates, empty otherwise.
	Roots []string
}

// ClaudeObservations reads every transcript under home/.claude/projects: each
// root file and every file at any depth under a root's directory (subagent and
// nested subagent files, kept even when the root's own file was pruned). Each
// observation carries the roots its file location and recorded session
// identity name. Ongoing collection and the rebuild both start here.
func ClaudeObservations(home string) ([]ClaudeObservation, error) {
	projects, err := filepath.Glob(filepath.Join(home, ".claude", "projects", "*"))
	if err != nil {
		return nil, err
	}
	var out []ClaudeObservation
	read := func(path, root string, child bool) error {
		obs, ok, err := transcript.ReadClaudeResponseObservations(path)
		if err != nil || !ok {
			return err
		}
		for _, o := range obs {
			roots := []string{root}
			if child && o.SessionID != "" && o.SessionID != root {
				roots = append(roots, o.SessionID)
			}
			out = append(out, ClaudeObservation{Source: path, Observation: o, Roots: roots})
		}
		return nil
	}
	for _, project := range projects {
		entries, err := os.ReadDir(project)
		if err != nil {
			continue
		}
		for _, e := range entries {
			path := filepath.Join(project, e.Name())
			if !e.IsDir() {
				if root, ok := strings.CutSuffix(e.Name(), ".jsonl"); ok {
					if err := read(path, root, false); err != nil {
						return nil, err
					}
				}
				continue
			}
			err := filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() || !strings.HasSuffix(p, ".jsonl") {
					return nil
				}
				return read(p, e.Name(), true)
			})
			if err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// ClaudeFileObservations reads one transcript under home/.claude/projects with
// the same root evidence ClaudeObservations gives it. A file outside that
// layout, or one that is gone, has none.
func ClaudeFileObservations(home, path string) ([]ClaudeObservation, error) {
	out, _, err := ClaudeFileObservationsFrom(home, path, 0)
	return out, err
}

// ClaudeFileObservationsFrom is ClaudeFileObservations of the lines from offset
// on; see transcript.ReadClaudeResponseObservationsFrom. The read it returns
// has no offsets when the file has no observations to give.
func ClaudeFileObservationsFrom(home, path string, offset int64) ([]ClaudeObservation, transcript.ClaudeResponseRead, error) {
	root, child, ok := ClaudeFileRoot(home, path)
	if !ok {
		return nil, transcript.ClaudeResponseRead{}, nil
	}
	read, ok, err := transcript.ReadClaudeResponseObservationsFrom(path, offset)
	if err != nil || !ok {
		return nil, read, err
	}
	var out []ClaudeObservation
	for _, o := range read.Observations {
		roots := []string{root}
		if child && o.SessionID != "" && o.SessionID != root {
			roots = append(roots, o.SessionID)
		}
		out = append(out, ClaudeObservation{Source: path, Observation: o, Roots: roots})
	}
	return out, read, nil
}

// ClaudeFileRoot is the root conversation a transcript's location under
// home/.claude/projects names; child says the file is below the root's folder.
// ok is false outside that layout.
func ClaudeFileRoot(home, path string) (root string, child, ok bool) {
	rel, err := filepath.Rel(filepath.Join(home, ".claude", "projects"), path)
	if err != nil {
		return "", false, false
	}
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) < 2 || !strings.HasSuffix(path, ".jsonl") {
		return "", false, false
	}
	root, child = parts[1], len(parts) > 2
	if !child {
		root = strings.TrimSuffix(root, ".jsonl")
	}
	return root, child, true
}

// Lineage is how a reconciled response's root is established.
func (r ClaudeResponse) Lineage() Lineage {
	switch len(r.Roots) {
	case 1:
		return LineageRoot
	case 0:
		return LineageMissing
	}
	return LineageConflicting
}

// ClaudeSessionDays reads every transcript under home/.claude/projects
// (subagent transcripts included) and returns each root's per-day deltas, with
// day boundaries taken in loc. Each response counts once and is priced by
// TurnCost. A response with missing or conflicting lineage is summed apart.
func ClaudeSessionDays(home string, loc *time.Location) ([]SessionDay, error) {
	obs, err := ClaudeObservations(home)
	if err != nil {
		return nil, err
	}
	type key struct{ id, day, lineage, roots string }
	sums := map[key]*SessionDay{}
	for _, r := range ReconcileClaudeResponses(obs, loc).Responses {
		if r.Day == "" {
			continue
		}
		l := r.Lineage()
		k := key{day: r.Day, lineage: string(l)}
		d := SessionDay{Day: r.Day, Lineage: l}
		if l == LineageRoot {
			k.id, d.SessionID = r.Roots[0], r.Roots[0]
		} else {
			k.roots = strings.Join(r.Roots, "\x00")
			d.Roots = r.Roots
		}
		sum := sums[k]
		if sum == nil {
			sum = &d
			sums[k] = sum
		}
		sum.Tokens += turnTokens(r.Usage)
		sum.Cost += r.CostUSD
	}
	out := make([]SessionDay, 0, len(sums))
	for _, d := range sums {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Day != b.Day {
			return a.Day < b.Day
		}
		if a.SessionID != b.SessionID {
			return a.SessionID < b.SessionID
		}
		if a.Lineage != b.Lineage {
			return a.Lineage < b.Lineage
		}
		return strings.Join(a.Roots, "\x00") < strings.Join(b.Roots, "\x00")
	})
	return out, nil
}
