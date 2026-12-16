// Package spendseed builds a scaled, seeded machine for the spend speed check:
// Claude transcripts and Codex rollouts on disk, plus filler records in
// spend.db that stand for the rest of a year of history. The same seed gives
// the same files and records.
package spendseed

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/transcript"
)

// perFile is how many responses (requests) each transcript (rollout) holds.
const perFile = 2

// Config is the size of a seeded machine.
type Config struct {
	Seed        uint64
	Records     int // total records of the store, file records included
	Transcripts int
	Rollouts    int
	Days        int
	End         time.Time // the last day of the history
	// Step is the step state of every filler record: spendstore.StepNone (the
	// zero value), spendstore.StepOld or a step key.
	Step string
}

// Full is a year at today's rate.
func Full(seed uint64, end time.Time) Config {
	return Config{Seed: seed, Records: 2_400_000, Transcripts: 9_700, Rollouts: 960, Days: 365, End: end}
}

// Small is a few records and files, for tests.
func Small(seed uint64, end time.Time) Config {
	return Config{Seed: seed, Records: 100, Transcripts: 6, Rollouts: 3, Days: 10, End: end}
}

// Counts is what WriteFiles put on disk.
type Counts struct {
	Transcripts, Rollouts int
	Responses, Requests   int // records the files hold
}

func (c Config) rng(stream uint64) *rand.Rand { return rand.New(rand.NewPCG(c.Seed, stream)) }

func (c Config) dayAt(r *rand.Rand) time.Time {
	d := c.End.UTC().Truncate(24*time.Hour).AddDate(0, 0, -r.IntN(c.Days))
	return d.Add(time.Duration(8+r.IntN(10))*time.Hour + time.Duration(r.IntN(3600))*time.Second)
}

// WriteFiles writes the transcripts and rollouts under home. Every file holds
// perFile records, so a fill of the tree stores Counts.Responses plus
// Counts.Requests records.
func (c Config) WriteFiles(home string) (Counts, error) {
	r := c.rng(1)
	for i := range c.Transcripts {
		session := fmt.Sprintf("sd%05d", i)
		var b strings.Builder
		for j := range perFile {
			ts := c.dayAt(r).Format(time.RFC3339)
			id := fmt.Sprintf("%s_%d", session, j)
			fmt.Fprintf(&b, `{"type":"assistant","timestamp":%q,"requestId":"req_%s","message":{"id":"msg_%s","model":"claude-sonnet-4-5","usage":{"input_tokens":%d,"output_tokens":%d}}}`+"\n",
				ts, id, id, 1000+r.IntN(9000), 10+r.IntN(900))
		}
		path := transcript.PathIn(home, "/work/"+session, session)
		if err := writeFile(path, b.String()); err != nil {
			return Counts{}, err
		}
	}
	for i := range c.Rollouts {
		id := fmt.Sprintf("sdc%05d", i)
		start := c.dayAt(r)
		var reqs []RolloutRequest
		for j := range perFile {
			reqs = append(reqs, RolloutRequest{At: start.Add(time.Duration(j+1) * time.Minute),
				Input: int64(1000 + r.IntN(9000)), Output: int64(10 + r.IntN(900))})
		}
		body := strings.Join(RolloutLines(id, "/work", "gpt-5.1-codex", "", start, reqs), "\n") + "\n"
		name := fmt.Sprintf("rollout-%s-%s.jsonl", start.Format("2006-01-02T15-04-05"), id)
		path := filepath.Join(home, ".codex", "sessions", start.Format("2006"), start.Format("01"), start.Format("02"), name)
		if err := writeFile(path, body); err != nil {
			return Counts{}, err
		}
	}
	return Counts{Transcripts: c.Transcripts, Rollouts: c.Rollouts, Responses: c.Transcripts * perFile, Requests: c.Rollouts * perFile}, nil
}

// RolloutRequest is one model request of a rollout.
type RolloutRequest struct {
	At            time.Time
	Input, Output int64
}

func stampOf(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

// RolloutLines are the lines of a Codex rollout in recorded format: the meta,
// the model, and one token_count line per request, with running totals. A
// non-empty parent marks a fork.
func RolloutLines(id, cwd, model, parent string, start time.Time, reqs []RolloutRequest) []string {
	meta := fmt.Sprintf(`"id":%q,"cwd":%q`, id, cwd)
	if parent != "" {
		meta += fmt.Sprintf(`,"parent_thread_id":%q`, parent)
	}
	out := []string{
		fmt.Sprintf(`{"timestamp":%q,"type":"session_meta","payload":{%s}}`, stampOf(start), meta),
		fmt.Sprintf(`{"timestamp":%q,"type":"turn_context","payload":{"model":%q}}`, stampOf(start), model),
	}
	var in, outTok int64
	for _, q := range reqs {
		in += q.Input
		outTok += q.Output
		out = append(out, fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","info":{`+
			`"total_token_usage":{"input_tokens":%d,"cached_input_tokens":0,"cache_write_input_tokens":0,"output_tokens":%d,"total_tokens":%d},`+
			`"last_token_usage":{"input_tokens":%d,"cached_input_tokens":0,"cache_write_input_tokens":0,"output_tokens":%d,"total_tokens":%d}}}}`,
			stampOf(q.At), in, outTok, in+outTok, q.Input, q.Output, q.Input+q.Output))
	}
	return out
}

func writeFile(path, body string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(body), 0o644)
}

// FillStore adds the filler records: Records minus what the files hold, spread
// over the days, Claude and Codex alike. It returns how many it added.
func (c Config) FillStore(st *spendstore.Store) (int, error) {
	want := max(c.Records-c.Transcripts*perFile-c.Rollouts*perFile, 0)
	r := c.rng(2)
	groups := []string{"Queue", "Chat", "Design", "Other"}
	const batch = 50_000
	buf := make([]spendstore.Record, 0, batch)
	for i := range want {
		at := c.dayAt(r)
		rec := spendstore.Record{
			ID: fmt.Sprintf("filler-%07d", i), Harness: spendstore.HarnessClaude, At: at, Day: at.In(time.Local).Format(time.DateOnly),
			Root: fmt.Sprintf("root%02d", i%50), Project: "proj", Group: groups[r.IntN(len(groups))], Step: c.Step,
			Input: int64(r.IntN(9000)), Output: int64(r.IntN(900)), CacheRead: int64(r.IntN(50000)), CacheWrite: int64(r.IntN(5000)),
			Dollars: float64(r.IntN(400)) / 100,
		}
		if i%10 == 0 {
			rec.Harness, rec.Model = spendstore.HarnessCodex, "gpt-5.1-codex"
		}
		buf = append(buf, rec)
		if len(buf) == batch {
			if err := st.InsertAll(buf); err != nil {
				return i, err
			}
			buf = buf[:0]
		}
	}
	return want, st.InsertAll(buf)
}
