// Package claudelogin owns the server's one view of the Claude login: it runs
// the keychain and `claude auth status` checks on a schedule, and keeps the
// resulting state across restarts. See docs/specs/logout.md.
package claudelogin

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/fsutil"
)

// State is the state of the Claude login.
type State = claudeauth.State

const (
	StateNotApplicable = claudeauth.StateNotApplicable
	StateLoggedIn      = claudeauth.StateLoggedIn
	StateUnclear       = claudeauth.StateUnclear
	StateLoggedOut     = claudeauth.StateLoggedOut
	StateLocked        = claudeauth.StateLocked
)

// Status is what is known about the login.
type Status struct {
	State State `json:"state"`
	// Known is false until the first successful status read. Consumers treat an
	// unknown state like StateNotApplicable.
	Known bool `json:"known"`
	// LoggedIn is what the last status read said; State may disagree.
	LoggedIn   bool      `json:"loggedIn"`
	AuthMethod string    `json:"authMethod,omitempty"`
	Email      string    `json:"email,omitempty"`
	Plan       string    `json:"plan,omitempty"`
	ExpiresAt  time.Time `json:"expiresAt,omitzero"`
	// UnclearSince is when the unclear state began, on the login clock; zero in
	// every other state.
	UnclearSince time.Time `json:"unclearSince,omitzero"`
}

func (s Status) equal(o Status) bool {
	sameTimes := s.ExpiresAt.Equal(o.ExpiresAt) && s.UnclearSince.Equal(o.UnclearSince)
	s.ExpiresAt, o.ExpiresAt = time.Time{}, time.Time{}
	s.UnclearSince, o.UnclearSince = time.Time{}, time.Time{}
	return sameTimes && s == o
}

// The schedule and the limit of one program, from the spec.
const (
	defaultCheckInterval        = 5 * time.Minute
	defaultBlockedCheckInterval = 30 * time.Second
	defaultProgramTimeout       = 30 * time.Second
	defaultUnclearWindow        = 15 * time.Minute
	defaultTestInterval         = 5 * time.Minute
	defaultTestTimeout          = 3 * time.Minute
	defaultSignInLinkTimeout    = time.Minute
	defaultSignInTimeout        = 15 * time.Minute
)

var defaultRetryDelays = []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute}

// Options tune the module; a zero field means the spec value.
type Options struct {
	// Off runs no check and loads no saved state.
	Off bool
	// GOOS picks the platform's checks; empty means the real one.
	GOOS                 string
	CheckInterval        time.Duration
	BlockedCheckInterval time.Duration
	ProgramTimeout       time.Duration
	// UnclearWindow is how long the unclear state lasts before a failed test
	// declares the logout, and TestInterval the time between periodic tests.
	// Both are measured on the login clock.
	UnclearWindow time.Duration
	TestInterval  time.Duration
	// TestTimeout is the real time one test request may run.
	TestTimeout time.Duration
	// RetryDelays are the Login hold's waits before each "continue" to an agent
	// that still fails while the login works, on the login clock.
	RetryDelays []time.Duration
	// SignInLinkTimeout is how long a sign-in may show no link, and SignInTimeout
	// how long it may run, both from its start and on the login clock.
	SignInLinkTimeout time.Duration
	SignInTimeout     time.Duration
	// ClockFile moves the login clock ahead by the duration written in it. A
	// test seam.
	ClockFile string
	// Location is the time zone of the early warning's dates; nil means
	// time.Local.
	Location *time.Location
}

func (o Options) withDefaults() Options {
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.CheckInterval == 0 {
		o.CheckInterval = defaultCheckInterval
	}
	if o.BlockedCheckInterval == 0 {
		o.BlockedCheckInterval = defaultBlockedCheckInterval
	}
	if o.ProgramTimeout == 0 {
		o.ProgramTimeout = defaultProgramTimeout
	}
	if o.UnclearWindow == 0 {
		o.UnclearWindow = defaultUnclearWindow
	}
	if o.TestInterval == 0 {
		o.TestInterval = defaultTestInterval
	}
	if o.TestTimeout == 0 {
		o.TestTimeout = defaultTestTimeout
	}
	if o.RetryDelays == nil {
		o.RetryDelays = defaultRetryDelays
	}
	if o.SignInLinkTimeout == 0 {
		o.SignInLinkTimeout = defaultSignInLinkTimeout
	}
	if o.SignInTimeout == 0 {
		o.SignInTimeout = defaultSignInTimeout
	}
	if o.Location == nil {
		o.Location = time.Local
	}
	return o
}

// Deps is what New needs.
type Deps struct {
	// Env is the env gx's agents run with; both programs get it.
	Env      []string
	LookPath func(file string) (string, error)
	StateDir string
	Log      *slog.Logger
	Options  Options
	// Changed runs when Block changes; nil means nobody is told.
	Changed func()
	// TicketsWaiting reports whether a Claude ticket waits for the login; nil
	// means none does.
	TicketsWaiting func() bool
	// Notifier sends the login's notices; nil sends none.
	Notifier Notifier
	// Quiet reports a rest period, which holds the notices back; nil means there
	// is none. OnQuietEnd registers what to run when one ends.
	Quiet      func() bool
	OnQuietEnd func(func())
}

const stateFileName = "claude-login.json"

// saved is the state file. Later fields go beside the embedded Status.
type saved struct {
	Status
	counters
	// Seen are the keys of the agent errors already acted on, oldest first.
	Seen []string `json:"seen,omitempty"`
	// Recovered are the keys seen before a block last ended: their errors are
	// over.
	Recovered []string `json:"recovered,omitempty"`
	noticeMarks
}

// counters are the ones claudeauth.Snapshot documents.
type counters struct {
	Releases  uint64 `json:"releases"`
	Successes uint64 `json:"successes"`
	Blocks    uint64 `json:"blocks"`
}

// pass is one running check.
type pass struct {
	done chan struct{}
	// forced means a caller of this pass asked for a test request.
	forced bool
	// run is the test request the pass started or joined, set before done closes.
	run *testRun
}

// Login holds the login state. Its methods are safe for concurrent use.
type Login struct {
	env      []string
	lookPath func(string) (string, error)
	path     string
	log      *slog.Logger
	opts     Options
	clock    *Clock

	// ctx ends every check, shared by all callers, when Run ends.
	ctx    context.Context
	cancel context.CancelFunc
	checks sync.WaitGroup
	// probing serialises the keychain and status reads and the state changes, so
	// an older reading never lands after a newer one. A test request runs
	// outside it, so checks go on and can find the keychain locked meanwhile.
	probing sync.Mutex
	// checked wakes Run to time the next check again.
	checked chan struct{}

	changedBlock   func()
	ticketsWaiting func() bool
	notices        notices
	signIn         signIns
	// published is the last encoded Block, guarded by probing.
	published []byte

	// saving orders the writes of the state file.
	saving sync.Mutex

	mu        sync.Mutex
	status    Status
	counts    counters
	seen      []string
	recovered []string
	changed   chan struct{} // closed and replaced when the snapshot changes
	inflight  *pass         // nil when no check runs
	last      time.Time     // end of the last check, on clock
	test      *testRun      // nil when no test request runs
	// lastTest is when the last test request began, on clock.
	lastTest time.Time
	// retry makes the next check test: a trigger got an unclear result.
	retry bool
	// locks counts the keychain checks that found it locked.
	locks uint64
	// stopped is set once a check ends not applicable: no program runs again
	// until the next start.
	stopped  bool
	onChange []func(prev, next Status)
}

// New loads the saved state, so it holds before the first check ends.
func New(d Deps) *Login {
	opts := d.Options.withDefaults()
	if d.TicketsWaiting == nil {
		d.TicketsWaiting = func() bool { return false }
	}
	if d.Quiet == nil {
		d.Quiet = func() bool { return false }
	}
	l := &Login{
		env: d.Env, lookPath: d.LookPath, path: filepath.Join(d.StateDir, stateFileName), log: d.Log,
		opts: opts, clock: &Clock{file: opts.ClockFile}, checked: make(chan struct{}, 1),
		status: Status{State: StateNotApplicable}, stopped: opts.Off, changed: make(chan struct{}),
		changedBlock: d.Changed, ticketsWaiting: d.TicketsWaiting,
	}
	if d.Notifier != nil {
		l.notices.notifier, l.notices.now, l.notices.save = d.Notifier, l.clock.Now, l.save
		l.notices.quiet, l.notices.status = d.Quiet, l.Status
		l.notices.warning = func(s Status, now time.Time) (Warning, bool) { return warning(s, now, l.opts.Location) }
		l.OnChange(l.notices.onChange)
		if d.OnQuietEnd != nil {
			d.OnQuietEnd(l.notices.sendHeld)
		}
	}
	l.signIn.login = l
	l.signIn.file = recordFile{path: filepath.Join(d.StateDir, recordFileName), log: d.Log}
	// A restart sends nothing: the first periodic test is a whole interval away.
	l.lastTest = l.clock.Now()
	l.ctx, l.cancel = context.WithCancel(context.Background())
	if !opts.Off {
		l.load()
	}
	l.published = l.encodeBlock()
	return l
}

func (l *Login) load() {
	data, err := os.ReadFile(l.path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var s saved
	if err == nil {
		err = json.Unmarshal(data, &s)
	}
	if err != nil {
		l.log.Warn("reading the saved Claude login state failed", "err", err)
		return
	}
	l.status, l.counts, l.seen, l.recovered = s.Status, s.counters, s.Seen, s.Recovered
	l.notices.marks = s.noticeMarks
}

// save writes the current state. It reads it under saving, so of two writers
// the later write holds the later state.
func (l *Login) save() {
	l.saving.Lock()
	defer l.saving.Unlock()
	l.mu.Lock()
	s := saved{Status: l.status, counters: l.counts, Seen: slices.Clone(l.seen), Recovered: slices.Clone(l.recovered)}
	s.noticeMarks = l.notices.saved()
	l.mu.Unlock()
	data, err := json.Marshal(s)
	if err == nil {
		err = fsutil.WriteFilePrivateAtomic(l.path, data)
	}
	if err != nil {
		l.log.Warn("saving the Claude login state failed", "err", err)
	}
}

// SignIns is the web sign-in flow.
func (l *Login) SignIns() *signIns { return &l.signIn }

// Now is the login clock's Now.
func (l *Login) Now() time.Time { return l.clock.Now() }

// After is the login clock's After.
func (l *Login) After(d time.Duration) (<-chan struct{}, func()) { return l.clock.After(d) }

// RetryDelays are Options.RetryDelays.
func (l *Login) RetryDelays() []time.Duration { return l.opts.RetryDelays }

// Status is the current state.
func (l *Login) Status() Status {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status
}

// Snapshot is the state and the counters of what happened to it.
func (l *Login) Snapshot() claudeauth.Snapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.snapshot()
}

// blocking reports whether s holds back Claude work. A login no read has
// described yet holds nothing back, even with the keychain locked: nothing would
// tell the person why.
func blocking(s Status) bool { return s.Known && s.State.Blocking() }

func (l *Login) snapshot() claudeauth.Snapshot {
	return claudeauth.Snapshot{
		State: l.status.State, Blocking: blocking(l.status),
		Releases: l.counts.Releases, Successes: l.counts.Successes, Blocks: l.counts.Blocks,
	}
}

// Changed is closed at the next change of the snapshot.
func (l *Login) Changed() <-chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.changed
}

// Done is closed when the server stops.
func (l *Login) Done() <-chan struct{} { return l.ctx.Done() }

// WaitUnblocked waits until the state is not blocking. It reports false when the
// server stops first.
func (l *Login) WaitUnblocked() bool {
	for {
		// Taken before the state is read, so no change falls between them.
		changed := l.Changed()
		if l.ctx.Err() != nil {
			return false
		}
		if !l.Snapshot().Blocking {
			return true
		}
		select {
		case <-changed:
		case <-l.ctx.Done():
			return false
		}
	}
}

// OnChange registers fn to run after each state change; register before Run.
// fn must not call Check, CheckAgain or CheckKeychain: it runs inside them.
func (l *Login) OnChange(fn func(prev, next Status)) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.onChange = append(l.onChange, fn)
}

// Run checks now and then on the schedule until ctx ends.
func (l *Login) Run(ctx context.Context) {
	defer func() {
		// Under mu, so no check starts after the Wait.
		l.mu.Lock()
		l.cancel()
		l.mu.Unlock()
		l.signIn.shutdown()
		l.checks.Wait()
	}()
	if l.opts.Off {
		<-ctx.Done()
		return
	}
	defer context.AfterFunc(ctx, l.cancel)()
	l.Check(ctx)
	for {
		stopped, next := l.nextCheck()
		if stopped {
			<-ctx.Done()
			return
		}
		due, drop := l.clock.After(next.Sub(l.clock.Now()))
		select {
		case <-ctx.Done():
			drop()
			return
		case <-l.checked:
			drop()
		case <-due:
			// The state may have changed since the timer was armed, so a check
			// starts only if one is still due now.
			if _, again := l.nextCheck(); !l.clock.Now().Before(again) {
				l.Check(ctx)
			}
		}
	}
}

// nextCheck is when the schedule next calls for a check, from the current state.
func (l *Login) nextCheck() (stopped bool, next time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	interval := l.opts.CheckInterval
	if l.status.State.Blocking() {
		interval = l.opts.BlockedCheckInterval
	}
	next = l.last.Add(interval)
	// A periodic test is a check too, so wake for the earlier of the two.
	if l.test == nil && periodic(l.status) {
		if t := l.lastTest.Add(l.opts.TestInterval); t.Before(next) {
			next = t
		}
	}
	return l.stopped, next
}

// Check runs a check, or joins the one running, and returns the state after it.
// It returns early, with the current state, when ctx ends. A test request the
// check calls for is started, not waited for.
func (l *Login) Check(ctx context.Context) Status {
	if p := l.join(false); p != nil {
		_ = wait(ctx, p.done)
	}
	return l.Status()
}

// join starts a check, or joins the one running; nil when none may run. forced
// asks the check to end with a test request.
func (l *Login) join(forced bool) *pass {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.inflight
	if p == nil {
		if l.stopped || l.ctx.Err() != nil {
			return nil
		}
		p = &pass{done: make(chan struct{})}
		l.inflight = p
		l.checks.Add(1)
		go l.check(p)
	}
	p.forced = p.forced || forced
	return p
}

func (l *Login) check(p *pass) {
	defer l.checks.Done()
	l.probing.Lock()
	defer l.probing.Unlock()
	prev := l.Status()
	kc, ran := l.probe()
	l.mu.Lock()
	if ran {
		p.run = l.testDue(prev, kc, p.forced)
	}
	l.inflight, l.last = nil, l.clock.Now()
	l.mu.Unlock()
	// Before done closes, so a caller of the check sees what it sent. At the first
	// check this also sends what a rest that ended while the server was down held.
	if ran {
		l.notices.refresh()
	}
	close(p.done)
	l.wake()
}

func (l *Login) wake() {
	select {
	case l.checked <- struct{}{}:
	default:
	}
}

// probe is one check: the PATH lookup, the keychain, then the status. ran is
// false when it learned nothing a test request could follow.
func (l *Login) probe() (kc keychain, ran bool) {
	if l.isStopped() {
		return keychainUnknown, false
	}
	claude, err := l.lookPath("claude")
	if err != nil {
		l.apply(Status{State: StateNotApplicable, Known: l.Status().Known}, true, false)
		return keychainUnknown, false
	}
	kc, err = l.readKeychain(l.ctx)
	if err != nil && l.ctx.Err() == nil {
		l.log.Warn("Claude login", "err", err)
	}
	st, err := l.readStatus(l.ctx, claude)
	if l.ctx.Err() != nil {
		return kc, false // a stopped server's killed programs say nothing about the login
	}
	if err != nil {
		l.log.Warn("Claude login", "err", err)
	}
	next, applies := derive(l.Status(), kc, st)
	l.apply(next, !applies, false)
	l.signIn.endIfLocked(kc)
	return kc, true
}

// derive is the state after a check. A nil st is a failed status read, and
// applies is false when the login is not gx's to watch.
func derive(prev Status, kc keychain, st *authStatus) (next Status, applies bool) {
	next = prev
	if st == nil {
		if prev.Known && prev.State == StateNotApplicable {
			return next, true
		}
		return withKeychain(next, kc), true
	}
	next = Status{
		State: prev.State, UnclearSince: prev.UnclearSince, Known: true,
		LoggedIn: st.LoggedIn, AuthMethod: st.AuthMethod, Email: st.Email, Plan: st.SubscriptionType,
	}
	if st.LoginExpiresAt != nil {
		next.ExpiresAt = *st.LoginExpiresAt
	}
	if st.AuthMethod != "claude.ai" && st.AuthMethod != "none" {
		next.State = StateNotApplicable
		return next, false
	}
	if next.State == StateNotApplicable {
		next.State = StateLoggedIn
	}
	return withKeychain(next, kc), true
}

// withKeychain applies a locked keychain. An unlocked one ends nothing by
// itself: only a test request does.
func withKeychain(s Status, kc keychain) Status {
	if kc == keychainShut {
		s.State = StateLocked
	}
	return s
}

// CheckKeychain runs the keychain check alone and updates the state with it.
// err means the check learned nothing. An unlock it finds leaves the state
// locked until the next check tests the login.
func (l *Login) CheckKeychain(ctx context.Context) (locked bool, err error) {
	l.probing.Lock()
	defer l.probing.Unlock()
	if l.isStopped() {
		return false, nil
	}
	kc, err := l.readKeychain(ctx)
	if err != nil {
		return false, err
	}
	l.apply(withKeychain(l.Status(), kc), false, false)
	l.signIn.endIfLocked(kc)
	l.wake()
	return kc == keychainShut, nil
}

func (l *Login) isStopped() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.stopped
}

// apply stores next, counts what it means, and saves and reports a change.
// succeeded says a successful test request led to next. The caller holds
// probing.
func (l *Login) apply(next Status, stop, succeeded bool) {
	defer l.publishChange()
	if next.State != StateUnclear {
		next.UnclearSince = time.Time{}
	}
	l.mu.Lock()
	prev, before, counted, fns := l.status, l.snapshot(), l.counts, l.onChange
	l.status = next
	l.stopped = l.stopped || stop
	if succeeded {
		l.counts.Successes++
	}
	if (blocking(prev) && !blocking(next)) || (succeeded && prev.State == StateUnclear) {
		l.counts.Releases++
	}
	if blocking(prev) && !blocking(next) {
		l.recovered = slices.Clone(l.seen)
	}
	// A locked login that only now becomes known keeps its State but starts a block.
	if blocking(next) && (!blocking(prev) || next.State != prev.State) {
		l.counts.Blocks++
	}
	dirty := !prev.equal(next) || counted != l.counts
	l.mu.Unlock()
	if !dirty {
		return
	}
	l.save()
	// Closed after the save, so what a waiter sees survives a restart.
	l.mu.Lock()
	if l.snapshot() != before {
		close(l.changed)
		l.changed = make(chan struct{})
	}
	l.mu.Unlock()
	if prev.equal(next) {
		return
	}
	for _, fn := range fns {
		fn(prev, next)
	}
}
