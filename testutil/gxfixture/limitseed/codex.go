package limitseed

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/testutil/spendseed"
)

// CodexRequest is one model request of a rollout, At after the rollout's start.
type CodexRequest struct {
	After         time.Duration
	Input, Output int64
}

// CodexRollout is one Codex rollout file in recorded format.
type CodexRollout struct {
	ID, Cwd, Model string
	Start          time.Time
	// Archived puts the file under archived_sessions, Zst writes it compressed.
	Archived, Zst bool
	// Unreadable writes a file whose first line is not a rollout, so the fill
	// cannot read it. Its ID starts with the date the file name carries.
	Unreadable bool
	// ModTime is the file's last write when set: an unreadable rollout makes
	// every day from its name to its last write partial, which is today otherwise.
	ModTime time.Time
	// Parent makes this a fork: its first Replay lines are the parent's first
	// requests, written again at Start.
	Parent string
	Replay int
	// Requests are the rollout's own requests, after the replayed ones.
	Requests []CodexRequest
}

// CodexUsage is the Codex data of a shape.
type CodexUsage struct{ Rollouts []CodexRollout }

// Path is where the rollout lives under a Codex home.
func (r CodexRollout) Path(home string) string {
	dir, ext := "sessions", ".jsonl"
	if r.Archived {
		dir = "archived_sessions"
	}
	if r.Zst {
		ext += ".zst"
	}
	return filepath.Join(home, dir, "rollout-"+r.ID+ext)
}

func (r CodexRollout) lines(parent *CodexRollout) []string {
	var reqs []spendseed.RolloutRequest
	if parent != nil {
		for _, q := range parent.Requests[:r.Replay] {
			reqs = append(reqs, spendseed.RolloutRequest{At: r.Start, Input: q.Input, Output: q.Output})
		}
	}
	for _, q := range r.Requests {
		reqs = append(reqs, spendseed.RolloutRequest{At: r.Start.Add(q.After), Input: q.Input, Output: q.Output})
	}
	return spendseed.RolloutLines(r.ID, r.Cwd, r.Model, r.Parent, r.Start, reqs)
}

// Seed writes every rollout under the Codex home.
func (u *CodexUsage) Seed(home string) error {
	byID := map[string]*CodexRollout{}
	for i := range u.Rollouts {
		byID[u.Rollouts[i].ID] = &u.Rollouts[i]
	}
	for _, r := range u.Rollouts {
		body := []byte(strings.Join(r.lines(byID[r.Parent]), "\n") + "\n")
		if r.Unreadable {
			body = []byte("not a rollout\n")
		}
		if r.Zst {
			enc, err := zstd.NewWriter(nil)
			if err != nil {
				return err
			}
			body = enc.EncodeAll(body, nil)
		}
		path := r.Path(home)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(path, body, 0o644); err != nil {
			return err
		}
		if !r.ModTime.IsZero() {
			if err := os.Chtimes(path, r.ModTime, r.ModTime); err != nil {
				return err
			}
		}
	}
	return nil
}

// CodexTotal is what the Codex data counts to: the requests the store holds,
// with the replayed and duplicate files left out.
type CodexTotal struct {
	Requests      int
	Input, Output int64
	Dollars       float64
}

// Expected is the unique requests of the data, at the model rates. A thread id
// that has several files counts once, and a fork's replayed lines are not its own.
func (u *CodexUsage) Expected() CodexTotal {
	var t CodexTotal
	seen := map[string]bool{}
	for _, r := range u.Rollouts {
		if seen[r.ID] {
			continue
		}
		seen[r.ID] = true
		for _, q := range r.Requests {
			t.Requests++
			t.Input += q.Input
			t.Output += q.Output
			t.Dollars += metrics.CodexRequestCost(codexsession.Request{Model: r.Model, Input: q.Input, Output: q.Output, Prompt: int(q.Input)})
		}
	}
	return t
}

// CodexSeed is the Codex usage of the spend-page shapes: plain, compressed,
// archived, a fork with replayed lines, and one thread in both sessions and
// archived_sessions. Requests are in the last two hours.
func CodexSeed(now time.Time) *CodexUsage {
	start := now.Add(-100 * time.Minute)
	const model, cwd = "gpt-5.1-codex", "/work/fixture"
	req := func(after time.Duration, in, out int64) CodexRequest {
		return CodexRequest{After: after, Input: in, Output: out}
	}
	plain := CodexRollout{ID: "00000000-0000-4000-8000-000000000001", Cwd: cwd, Model: model, Start: start,
		Requests: []CodexRequest{req(time.Minute, 4_000, 600), req(5*time.Minute, 6_000, 900), req(9*time.Minute, 8_000, 700)}}
	child := CodexRollout{ID: "00000000-0000-4000-8000-000000000002", Cwd: cwd, Model: model, Start: start.Add(20 * time.Minute),
		Parent: plain.ID, Replay: 2, Requests: []CodexRequest{req(2*time.Minute, 5_000, 500)}}
	return &CodexUsage{Rollouts: []CodexRollout{
		plain,
		child,
		{ID: "00000000-0000-4000-8000-000000000003", Cwd: cwd, Model: model, Start: start.Add(30 * time.Minute), Zst: true,
			Requests: []CodexRequest{req(time.Minute, 3_000, 300), req(4*time.Minute, 3_500, 350)}},
		{ID: "00000000-0000-4000-8000-000000000004", Cwd: cwd, Model: model, Start: start.Add(40 * time.Minute), Archived: true,
			Requests: []CodexRequest{req(time.Minute, 2_000, 200)}},
		// One thread in both directories: the sessions copy wins and counts once.
		{ID: "00000000-0000-4000-8000-000000000005", Cwd: cwd, Model: model, Start: start.Add(50 * time.Minute),
			Requests: []CodexRequest{req(time.Minute, 7_000, 800)}},
		{ID: "00000000-0000-4000-8000-000000000005", Cwd: cwd, Model: model, Start: start.Add(50 * time.Minute), Archived: true,
			Requests: []CodexRequest{req(time.Minute, 7_000, 800)}},
	}}
}
