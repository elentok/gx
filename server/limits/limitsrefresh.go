package limits

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/server/wire"
)

// limitReadsFile keeps when the limits were last read; see ReadState.
const limitReadsFile = "limit-reads.json"

// ReadState is the saved read state, all in epoch seconds; 0 means never.
type ReadState struct {
	LastAttempt  int64 `json:"last_attempt,omitempty"`
	ClaudeReadAt int64 `json:"claude_read_at,omitempty"`
	CodexReadAt  int64 `json:"codex_read_at,omitempty"`
}

// Reading is the result of one reading of both providers.
type Reading struct {
	Claude, Codex wire.UsageRefreshProvider
}

// skipped reports a reading that ran no provider, which counts as no attempt.
func (r Reading) skipped() bool {
	return r.Claude.State == wire.UsageRefreshStateSkipped && r.Codex.State == wire.UsageRefreshStateSkipped
}

// readStatus is the saved read state and the failed flags, which a restart
// turns off.
type readStatus struct {
	state                     ReadState
	claudeFailed, codexFailed bool
}

// flight is one running reading. result is set before done is closed.
type flight struct {
	done   chan struct{}
	result Reading
}

// refresher keeps one reading at a time and the status around it.
type refresher struct {
	path string
	// ctx is the readings' own, so a caller that goes away cancels nothing.
	ctx    context.Context
	cancel context.CancelFunc
	// attempted tells the timer to work out its due time again: a reading saved a
	// new last attempt, or an Override or a new warning threshold changed the rate.
	attempted chan struct{}

	mu      sync.Mutex
	status  readStatus
	running *flight // nil when no reading runs
}

// openRefresher loads the read state; a missing or corrupt file means never read.
func openRefresher(stateDir string) *refresher {
	r := &refresher{path: filepath.Join(stateDir, limitReadsFile), attempted: make(chan struct{}, 1)}
	r.ctx, r.cancel = context.WithCancel(context.Background())
	if data, err := os.ReadFile(r.path); err == nil {
		if json.Unmarshal(data, &r.status.state) != nil {
			r.status.state = ReadState{}
		}
	}
	return r
}

// stop cancels the running reading, waits for it and refuses later ones.
func (r *refresher) stop() {
	r.mu.Lock()
	r.cancel()
	f := r.running
	r.mu.Unlock()
	if f != nil {
		<-f.done
	}
}

// Refresh takes one reading of both providers and stores what it read. A call
// during a reading joins it. The error is ctx's when the caller stops waiting,
// or context.Canceled after Stop.
func (l *Limits) Refresh(ctx context.Context) (Reading, error) {
	f, err := l.joinReading()
	if err != nil {
		return Reading{}, err
	}
	select {
	case <-f.done:
		return f.result, nil
	case <-ctx.Done():
		return Reading{}, ctx.Err()
	}
}

// joinReading returns the running reading, or starts one.
func (l *Limits) joinReading() (*flight, error) {
	r := l.refresher
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.ctx.Err(); err != nil {
		return nil, err
	}
	if r.running == nil {
		r.running = &flight{done: make(chan struct{})}
		l.events.Publish(wire.EventLimitsReadStarted, "")
		go l.read(r.running)
	}
	return r.running, nil
}

func (l *Limits) read(f *flight) {
	timeout := l.cfg.ReadingTimeout
	if timeout <= 0 {
		timeout = readingTimeout
	}
	r := l.refresher
	attempt := l.cfg.ReadNow().Unix()
	var claude, codex readingResult
	var wg sync.WaitGroup
	wg.Go(func() { claude = runClaudeReading(r.ctx, l.lookPath, l.env, l.cfg.StateDir, timeout) })
	wg.Go(func() { codex = runCodexReading(r.ctx, l.lookPath, l.env, l.cfg.StateDir, timeout) })
	wg.Wait()

	now := time.Now().Unix()
	f.result.Claude = l.settle("claude", claude, func(got readingResult) error { return l.storeClaude(got, now) })
	f.result.Codex = l.settle("codex", codex, func(got readingResult) error { return l.storeCodex(got.report, now) })

	// One lock, so a later reading's started event follows this ended one.
	r.mu.Lock()
	defer r.mu.Unlock()
	r.note(attempt, now, f.result, l)
	r.running = nil
	l.events.Publish(wire.EventLimitsReadEnded, "")
	close(f.done)
}

// ApplySpendWarning tells open pages to refetch the usage summary when the
// spend warning threshold changed.
func (l *Limits) ApplySpendWarning(old, next float64) {
	if old != next {
		l.throttle.Trigger()
		l.refresher.wake()
	}
}

// settle stores one provider's result. A skip clears what is stored, so a number
// from a program that is gone does not stay; a failure keeps it.
func (l *Limits) settle(provider string, got readingResult, store func(readingResult) error) wire.UsageRefreshProvider {
	out := wire.UsageRefreshProvider{State: got.state, LimitsReport: got.report}
	err := got.err
	switch got.state {
	case wire.UsageRefreshStateOK:
		err = store(got)
		if provider == "claude" && err == nil {
			out.SpendLimit = l.spend.Block(l.cfg.ReadNow(), l.settings.Load().SpendWarnBelow)
			l.releaseOnRoom()
		}
	case wire.UsageRefreshStateSkipped:
		if err := store(readingResult{}); err != nil {
			l.log.Warn("clearing limits failed", "provider", provider, "err", err)
		}
	}
	if err != nil {
		l.log.Warn("limits reading failed", "provider", provider, "err", err)
		return wire.UsageRefreshProvider{State: wire.UsageRefreshStateFailed}
	}
	return out
}

// storeClaude makes got Claude's windows and Spend limit. An empty report over
// empty windows writes no windows.
func (l *Limits) storeClaude(got readingResult, now int64) error {
	report := got.report
	changed, err := l.spend.Apply(got.spend, now)
	if err != nil {
		return err
	}
	if changed {
		l.throttle.Trigger()
	}
	if _, err := l.spendHist.Record(got.spend, now); err != nil {
		return err
	}
	if report == (wire.LimitsReport{}) && l.store.read() == (wire.LimitsReport{}) {
		return nil
	}
	res, err := l.store.applyTimed(report, now)
	if err != nil {
		return err
	}
	if limitsVisiblyChanged(res.FiveHour) || limitsVisiblyChanged(res.SevenDay) {
		l.throttle.Trigger()
	}
	return l.history.recordTimed(wire.LimitIDClaude5h, wire.LimitIDClaudeWeekly, report, now)
}

// storeCodex is storeClaude for Codex, whose windows live in the history.
func (l *Limits) storeCodex(report wire.LimitsReport, now int64) error {
	before := l.codexWindows()
	if report == (wire.LimitsReport{}) && before == (wire.LimitsReport{}) {
		return nil
	}
	if err := l.history.recordTimed(wire.LimitIDCodex5h, wire.LimitIDCodexWeekly, report, now); err != nil {
		return err
	}
	if limitsVisiblyChanged(timedResult(before.FiveHour, report.FiveHour)) ||
		limitsVisiblyChanged(timedResult(before.SevenDay, report.SevenDay)) {
		l.throttle.Trigger()
	}
	return nil
}

func (l *Limits) codexWindows() wire.LimitsReport {
	window := func(id string) *wire.LimitWindow {
		s, ok := l.history.Latest(id)
		if !ok {
			return nil
		}
		return &wire.LimitWindow{UsedPercentage: s.UsedPercentage, ResetsAt: s.ResetsAt, ReceivedAt: s.ReceivedAt}
	}
	return wire.LimitsReport{FiveHour: window(wire.LimitIDCodex5h), SevenDay: window(wire.LimitIDCodexWeekly)}
}

// note takes a reading into the status; the caller holds mu. A reading that ran
// no provider, or that Stop cancelled, saves nothing.
func (r *refresher) note(attempt, readAt int64, got Reading, l *Limits) {
	if r.ctx.Err() != nil {
		return
	}
	r.status.claudeFailed = got.Claude.State == wire.UsageRefreshStateFailed
	r.status.codexFailed = got.Codex.State == wire.UsageRefreshStateFailed
	if got.skipped() {
		return
	}
	r.status.state.LastAttempt = attempt
	if got.Claude.State == wire.UsageRefreshStateOK {
		r.status.state.ClaudeReadAt = readAt
	}
	if got.Codex.State == wire.UsageRefreshStateOK {
		r.status.state.CodexReadAt = readAt
	}
	data, err := json.Marshal(r.status.state)
	if err == nil {
		err = fsutil.WriteFilePrivateAtomic(r.path, data)
	}
	if err != nil {
		l.log.Warn("saving the limits read state failed", "err", err)
	}
	r.wake()
}

// wake asks the timer for its due time again, without blocking.
func (r *refresher) wake() {
	select {
	case r.attempted <- struct{}{}:
	default:
	}
}

func (l *Limits) readStatus() readStatus {
	status, _ := l.readSnapshot()
	return status
}

// readSnapshot is the status and whether a reading runs, taken together.
func (l *Limits) readSnapshot() (readStatus, bool) {
	l.refresher.mu.Lock()
	defer l.refresher.mu.Unlock()
	return l.refresher.status, l.refresher.running != nil
}
