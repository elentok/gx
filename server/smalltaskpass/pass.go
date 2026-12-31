// Package smalltaskpass gives each ended Small task run its real start and end
// from the chat's transcript, and ends an open run whose list went away.
package smalltaskpass

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/server/limits"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/server/smalltaskpass/smalltaskmeasure"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/spendstore"
)

// Config is what the pass reads.
type Config struct {
	StateDir string
	// Env locates the harness's transcripts.
	Env []string
	// CodexHome locates Codex's rollouts.
	CodexHome func() (string, error)
	// ConversationsDir holds the conversation records.
	ConversationsDir string
	// Interval spaces the passes; zero means limits.DefaultPoll.
	Interval time.Duration
	Sessions func() ([]sessions.Meta, error)
	Log      *slog.Logger
}

// Pass measures the Small task runs.
type Pass struct {
	cfg Config

	mu sync.Mutex
	// seen holds, per run that waits for its turn to end, what its files looked
	// like at the pass before.
	seen map[string]string
}

// New builds a pass; it does nothing until Run or Once.
func New(cfg Config) *Pass { return &Pass{cfg: cfg} }

// Run passes once the migrations end and then at each interval, until ctx ends.
func (p *Pass) Run(ctx context.Context, migrated <-chan struct{}) {
	select {
	case <-migrated:
	case <-ctx.Done():
		return
	}
	interval := p.cfg.Interval
	if interval <= 0 {
		interval = limits.DefaultPoll
	}
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		p.Once()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

// Once runs a single pass.
func (p *Pass) Once() {
	p.mu.Lock()
	defer p.mu.Unlock()
	err := spendstore.WithSmallTasks(p.cfg.StateDir, p.pass)
	if err != nil {
		p.cfg.Log.Warn("measuring small tasks failed", "err", err)
	}
}

func (p *Pass) pass(st *spendstore.SmallTasks) error {
	// The runs are read before the lists: a run in the store already had its
	// list saved, so a run that starts in between is not taken for a lost one.
	runs, err := st.SmallTaskRuns()
	if err != nil {
		return err
	}
	metas, err := p.cfg.Sessions()
	if err != nil {
		return err
	}
	dropped := false
	for _, r := range runs {
		listed := slices.ContainsFunc(metas, func(m sessions.Meta) bool { return lists(m, r.ID) })
		if r.Outcome != "" || listed {
			continue
		}
		if err := st.DropSmallTaskRun(r.ID, "", time.Now()); err != nil {
			return err
		}
		dropped = true
	}
	if dropped {
		if runs, err = st.SmallTaskRuns(); err != nil {
			return err
		}
	}
	seen := map[string]string{}
	var errs []error
	for _, r := range runs {
		// Another harness's run waits for a reader of its transcripts.
		read := r.Harness == string(harness.Claude) || r.Harness == string(harness.Codex)
		if r.Outcome == "" || r.Measured || !read {
			continue
		}
		if err := p.measure(st, r, runs, metas, seen); err != nil {
			errs = append(errs, fmt.Errorf("run %s: %w", r.ID, err))
		}
	}
	p.seen = seen
	return errors.Join(errs...)
}

// measure saves r's real start and end once its turn is over.
func (p *Pass) measure(st *spendstore.SmallTasks, r spendstore.SmallTaskRun, runs []spendstore.SmallTaskRun,
	metas []sessions.Meta, seen map[string]string,
) error {
	chat, err := p.chatOf(st, r)
	if err != nil {
		return err
	}
	convs, paths := chat.ids, chat.paths()
	if len(paths) == 0 {
		return st.SaveSmallTaskMeasure(r, r.Start, r.End, convs)
	}
	// Taken before the read, so a line written during it shows at the next pass.
	sig, err := signature(paths)
	if err != nil {
		return err
	}
	log, err := smalltaskmeasure.ReadChatLog(chat.transcripts())
	if err != nil {
		return err
	}
	report, err := lastReport(st, r)
	if err != nil {
		return err
	}
	if !turnOver(log, report) && !exitedOrPromptableAndStill(r, convs, metas, p.seen[r.ID] == sig) {
		seen[r.ID] = sig
		return nil
	}
	start, end := span(log, r, runs)
	if err := p.measureValues(&r, chat, start, end); err != nil {
		return err
	}
	return st.SaveSmallTaskMeasure(r, start, end, convs)
}

// measureValues sets r's agent time and question count.
func (p *Pass) measureValues(r *spendstore.SmallTaskRun, chat runChat, start, end time.Time) (err error) {
	if chat.gone {
		return nil
	}
	t := chat.transcripts()
	if len(t.Codex) > 0 {
		if t.CodexHome, err = p.cfg.CodexHome(); err != nil {
			return err
		}
	}
	r.AgentSeconds, r.Questions, err = smalltaskmeasure.Measure(t, start, end)
	return err
}

func signature(paths []string) (string, error) {
	var sig strings.Builder
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&sig, "%s %d %d\n", path, info.Size(), info.ModTime().UnixNano())
	}
	return sig.String(), nil
}

func lists(m sessions.Meta, runID string) bool {
	return m.Progress != nil && m.Progress.RunID == runID
}

// exitedOrPromptableAndStill reports whether the sessions of r's chat show its
// turn is over: all exited or gone, or all waiting for the person while the
// files did not change.
func exitedOrPromptableAndStill(r spendstore.SmallTaskRun, convs []string, metas []sessions.Meta, still bool) bool {
	exited, promptable := true, true
	for _, m := range metas {
		if !lists(m, r.ID) && (r.ChatID == "" || m.ChatIdentity() != r.ChatID) &&
			!slices.Contains(convs, m.ConversationID) {
			continue
		}
		if m.Status.State != wire.SessionExited {
			exited = false
			promptable = promptable && m.Status.Promptable()
		}
	}
	return exited || promptable && still
}

// lastReport is when r was last reported on.
func lastReport(st *spendstore.SmallTasks, r spendstore.SmallTaskRun) (time.Time, error) {
	if r.EndReported {
		return r.End, nil
	}
	stretches, err := st.SmallTaskStretches(r.ID)
	if err != nil || len(stretches) == 0 {
		return r.Start, err
	}
	return stretches[len(stretches)-1].From, nil
}

// turnOver reports whether the chat itself shows that the turn of the report
// ended.
func turnOver(c smalltaskmeasure.ChatLog, report time.Time) bool {
	_, ended := smalltaskmeasure.FirstFrom(c.Ends, report)
	_, spoke := smalltaskmeasure.FirstFrom(c.Person, report.Add(1))
	_, began := smalltaskmeasure.FirstFrom(c.Starts, report.Add(1))
	return ended || spoke || began
}

// span is r's start and end as the chat shows them.
func span(c smalltaskmeasure.ChatLog, r spendstore.SmallTaskRun, runs []spendstore.SmallTaskRun) (start, end time.Time) {
	start = startOf(c, r, runs)
	next := slices.IndexFunc(runs, func(o spendstore.SmallTaskRun) bool { return o.ID == r.ReplacedBy })
	switch {
	case r.EndReported:
		end = c.EndAfter(r.Harness, r.End)
		// A list declared before the turn ended takes the rest of it.
		if slices.ContainsFunc(runs, func(o spendstore.SmallTaskRun) bool {
			return sameChat(o, r) && !o.Start.Before(r.End) && !o.Start.After(end)
		}) {
			end = r.End
		}
	case next >= 0:
		end, _ = smalltaskmeasure.LastBefore(c.Lines, startOf(c, runs[next], runs))
	default:
		end, _ = smalltaskmeasure.LastBefore(c.Lines, r.End.Add(1))
	}
	if end.Before(start) {
		end = start
	}
	return start, end
}

// startOf is the start of the turn which declared r's list, or just past the
// end of a run of the chat that was reported over in that turn: a cost window
// includes both its ends, so two runs must not share an instant.
func startOf(c smalltaskmeasure.ChatLog, r spendstore.SmallTaskRun, runs []spendstore.SmallTaskRun) time.Time {
	start := turnStart(c, r)
	for _, o := range runs {
		if sameChat(o, r) && o.EndReported && !o.End.After(r.Start) && !o.End.Before(start) {
			start = o.End.Add(1)
		}
	}
	return start
}

func sameChat(a, b spendstore.SmallTaskRun) bool {
	return a.ID != b.ID && a.ChatID != "" && a.ChatID == b.ChatID
}

// turnStart is the Person's message that began the turn which declared r's list.
// Where the chat marks turn starts, that is the turn's first message, as a
// later one only steers it.
func turnStart(c smalltaskmeasure.ChatLog, r spendstore.SmallTaskRun) time.Time {
	declared := r.Start.Add(1)
	if turn, ok := smalltaskmeasure.LastBefore(c.Starts, declared); ok {
		if at, ok := smalltaskmeasure.FirstFrom(c.Person, turn); ok && at.Before(declared) {
			return at
		}
	}
	if at, ok := smalltaskmeasure.LastBefore(c.Person, declared); ok {
		return at
	}
	return r.Start
}
