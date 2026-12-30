package rest

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/server/broker"
	"github.com/elentok/gx/server/wire"
)

const stateFileName = "rest.json"

// Runner is the live Rest engine: the core's state, the settings, the clock,
// the files and the timers that move a Rest period without a request.
type Runner struct {
	mu                     sync.Mutex
	path                   string
	records                *Records
	events                 *broker.Broker
	cfg                    func() config.MentalHealthConfig
	now                    func() time.Time
	state                  State
	view                   View
	timer                  *time.Timer
	started                bool
	closed                 bool
	breakMessage, breakSub string
	onQuietEnd             []func()
}

// Open loads the persisted state from stateDir. cfg is read on every call, so
// a settings change needs no copy. It reads no settings until Start.
func Open(stateDir string, events *broker.Broker, cfg func() config.MentalHealthConfig, now func() time.Time, opts ...Option) (*Runner, error) {
	records, err := OpenRecords(stateDir, now)
	if err != nil {
		return nil, err
	}
	r := &Runner{path: filepath.Join(stateDir, stateFileName), records: records, events: events, cfg: cfg, now: now}
	for _, o := range opts {
		o(r)
	}
	if err := r.load(); err != nil {
		return nil, err
	}
	return r, nil
}

// Option changes how Open builds the runner.
type Option func(*Runner)

// WithBreakText makes every Break the runner starts show these two lines. A
// fixture uses it; production passes no option.
func WithBreakText(message, sub string) Option {
	return func(r *Runner) { r.breakMessage, r.breakSub = message, sub }
}

func (r *Runner) input(ev Event) Input {
	return Input{State: r.state, Config: r.cfg(), Now: r.now(), Event: ev, BreakMessage: r.breakMessage, BreakSub: r.breakSub}
}

// Records is the store of Break starts, dropped Breaks and unlocks.
func (r *Runner) Records() *Records { return r.records }

// Start brings the loaded state up to date with the settings and the clock
// and arms the timers.
func (r *Runner) Start() error {
	r.mu.Lock()
	r.started = true
	r.mu.Unlock()
	_, err := r.apply(Event{Kind: EventTick})
	return err
}

// Close stops the timers.
func (r *Runner) Close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	r.stopTimerLocked()
}

// View is the current view. It changes nothing.
func (r *Runner) View() View {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stepLocked().View
}

// stepLocked is the read-only tick both Status and View recompute from.
func (r *Runner) stepLocked() Result {
	return Step(Input{State: r.state, Config: r.cfg(), Now: r.now(), Event: Event{Kind: EventTick}})
}

// Quiet is the one predicate Banner, sound and Chat ask. It reads the same
// recomputed view as View and Status, so it never lags the stored state.
func (r *Runner) Quiet() bool { return r.View().Quiet() }

// OnQuietEnd adds a func run after the stored view stops being quiet. A
// broker subscription would not do: it can drop a slow subscriber.
func (r *Runner) OnQuietEnd(fn func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.onQuietEnd = append(r.onQuietEnd, fn)
}

// Active counts one active minute.
func (r *Runner) Active() (Result, error) { return r.apply(Event{Kind: EventActive}) }

// Unlock tries to end the running Rest period with the typed sentence. A wrong
// sentence comes back as Result.Refusal, not as an error.
func (r *Runner) Unlock(sentence string) (Result, error) {
	return r.apply(Event{Kind: EventUnlock, Sentence: sentence})
}

// SettingsChanged delivers a settings change; the core ends what no longer holds.
func (r *Runner) SettingsChanged() (Result, error) { return r.apply(Event{Kind: EventSettings}) }

// Tick is the passage of time. A timer calls it, and so does a test.
func (r *Runner) Tick() (Result, error) { return r.apply(Event{Kind: EventTick}) }

func (r *Runner) apply(ev Event) (Result, error) {
	res, quietEnded, err := r.step(ev)
	// Outside mu: the hooks call Quiet.
	for _, fn := range quietEnded {
		fn()
	}
	return res, err
}

// step stores what ev leads to. quietEnded holds the hooks to run, none when
// none is due.
func (r *Runner) step(ev Event) (res Result, quietEnded []func(), err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	res = Step(r.input(ev))
	stateChanged := !reflect.DeepEqual(r.state, res.State)
	changed := stateChanged || !sameView(r.view, res.View)
	if r.view.Quiet() && !res.View.Quiet() {
		quietEnded = r.onQuietEnd
	}
	r.state, r.view = res.State, res.View
	if stateChanged {
		err = r.save()
	}
	err = errors.Join(err, r.records.Append(res.Records...))
	r.scheduleLocked(res.View.Now)
	if changed {
		r.events.Publish(wire.EventRestChanged, "")
	}
	return res, quietEnded, err
}

// sameView compares what clients see, ignoring the time the view was made for.
func sameView(a, b View) bool {
	a.Now, b.Now = time.Time{}, time.Time{}
	return reflect.DeepEqual(a, b)
}

func (r *Runner) stopTimerLocked() {
	if r.timer != nil {
		r.timer.Stop()
		r.timer = nil
	}
}

// scheduleLocked arms the timer for the next wake after stepped, the time of the
// last step. A later reading would skip a wake that fell due since then, and no
// timer would ever run it.
func (r *Runner) scheduleLocked(stepped time.Time) {
	r.stopTimerLocked()
	if r.closed || !r.started {
		return
	}
	if at, ok := NextWake(r.cfg(), r.state, stepped); ok {
		r.timer = time.AfterFunc(at.Sub(r.now()), func() { _, _ = r.Tick() })
	}
}

type persisted struct {
	WorkCount    int       `json:"work_count"`
	LastActive   time.Time `json:"last_active,omitzero"`
	Period       *Period   `json:"period,omitempty"`
	QuietUntil   time.Time `json:"quiet_until,omitzero"`
	UnlockedKind Kind      `json:"unlocked_kind,omitempty"`
}

// save writes through a rename so a crash never leaves a torn file.
func (r *Runner) save() error {
	p := persisted{
		WorkCount: r.state.WorkCount, LastActive: r.state.LastActive, Period: r.state.Period,
		QuietUntil: r.state.QuietUntil, UnlockedKind: r.state.UnlockedKind,
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	tmp := r.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, r.path)
}

// load reads the persisted state. Times come back in the clock's location, as
// Bedtime is read in the location of the times the core is given.
func (r *Runner) load() error {
	data, err := os.ReadFile(r.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var p persisted
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}
	loc := r.now().Location()
	r.state = State{
		WorkCount: p.WorkCount, LastActive: p.LastActive.In(loc),
		QuietUntil: p.QuietUntil.In(loc), UnlockedKind: p.UnlockedKind,
	}
	if pe := p.Period; pe != nil {
		pe.Start, pe.End = pe.Start.In(loc), pe.End.In(loc)
		r.state.Period = pe
	}
	return nil
}
