package settings

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/config/agentenv"
	"github.com/elentok/gx/osnotify"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/storecommit"
)

// Publisher streams one event to the clients.
type Publisher interface {
	PublishEvent(ev wire.Event)
}

// Startup is what the server started with. A reload only compares the config
// against it, to warn about a key that needs a restart.
type Startup struct {
	TicketStore string
	// Config holds the values the server started with, at least for every
	// registry key flagged Restart; startupOnlyChanges reads those by key path.
	Config config.Config
}

// Options wires a Holder to the root.
type Options struct {
	// ConfigPath is the config file a reload reads; empty means reload is
	// unavailable.
	ConfigPath string
	Startup    Startup
	// WatchDebounce turns an editor's burst of events into one reload; zero
	// means the default.
	WatchDebounce time.Duration
	// WatchAfter arms that debounce; nil means time.After.
	WatchAfter func(time.Duration) <-chan time.Time
	Notifier   osnotify.Notifier
	Log        *slog.Logger
	Events     Publisher
	// Env is the environment the store commit loop runs git under.
	Env []string
	// HardStopAt is when the hard-limit grace countdown ends; zero when none runs.
	HardStopAt func() time.Time
}

// Holder is the live settings and what changes them: the reload, its status,
// the config watcher and the store commit loops that follow the settings. The
// zero value holds empty settings and cannot reload.
type Holder struct {
	cur  atomic.Pointer[Settings]
	opts Options
	// mu serializes config reloads. It is also taken by whatever must not
	// interleave with one (the budget's grace countdown).
	mu       sync.Mutex
	appliers Appliers
	history  history
	// commits is the ticket store's loop, docsCommits the docs folder's.
	commits, docsCommits commitLoop
	// watch runs the config watcher; guarded by mu, so a reload toggling
	// server.watch-config only ever cancels a context.
	watch watch
	// lastRead is the bytes the latest reload read; webSaved is the bytes of
	// the latest web save's reload, which the watcher must not reload again.
	// Both guarded by mu.
	lastRead, webSaved []byte
	// loggedSkipped is the skipped server.tab-env list the last reload logged,
	// so an unchanged file does not log it again. Guarded by mu.
	loggedSkipped []agentenv.Skipped
}

// ownWrite reports whether data is what a web save just wrote and reloaded.
func (h *Holder) ownWrite(data []byte) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.webSaved != nil && bytes.Equal(data, h.webSaved)
}

// Init gives the holder its wiring; call it once, before the server serves.
func (h *Holder) Init(opts Options) {
	h.opts = opts
	h.commits.pushRemote = func(s Settings) string { return s.StorePushRemote }
	h.docsCommits.pushRemote = func(s Settings) string { return s.DocsPushRemote }
}

// SetAppliers registers what a reload applies outside this package.
func (h *Holder) SetAppliers(a Appliers) { h.appliers = a }

// Load returns the live settings. A reader loads it once per decision.
func (h *Holder) Load() *Settings { return h.cur.Load() }

// Store replaces the live settings; a reload swaps in a new value and never
// mutates the old one.
func (h *Holder) Store(s *Settings) { h.cur.Store(s) }

// CostLimits are the live resolved cost colour limits. A nil holder, or
// settings that never set them, give the config defaults.
func (h *Holder) CostLimits() (orange, red float64) {
	def := config.DefaultBudgetConfig()
	if h == nil {
		return def.CostOrangeLimit, def.CostRedLimit
	}
	s := h.Load()
	if s == nil || s.CostOrangeLimit <= 0 || s.CostRedLimit <= 0 {
		return def.CostOrangeLimit, def.CostRedLimit
	}
	return s.CostOrangeLimit, s.CostRedLimit
}

// Lock and Unlock hold off reloads. The holder is passed by pointer, never copied.
func (h *Holder) Lock()   { h.mu.Lock() }
func (h *Holder) Unlock() { h.mu.Unlock() }

// LockReload holds the reload lock until the returned func runs, so a test can
// keep a reload in flight.
func (h *Holder) LockReload() (unlock func()) {
	h.mu.Lock()
	return h.mu.Unlock
}

// HardStopAt is the config status's grace countdown deadline.
func (h *Holder) HardStopAt() time.Time { return h.Status().HardStopAt }

// LiveDiskSpace is the disk-space settings the server currently runs on.
func (h *Holder) LiveDiskSpace() config.DiskSpaceConfig { return h.Load().DiskSpace }

// StartStoreCommits makes the server the committer of the ticket store and the
// docs folder, and commits edits made while it was down. A loop that fails to
// start is logged and does not stop the other one.
func (h *Holder) StartStoreCommits() (stop func()) {
	h.mu.Lock()
	set := h.Load()
	type started struct {
		loop *storecommit.Loop
		dir  string
	}
	var loops []started
	start := func(c *commitLoop, dir string) {
		if loop := c.start(dir, *set, h.opts); loop != nil {
			loops = append(loops, started{loop, dir})
		}
	}
	if store := h.opts.Startup.TicketStore; store != "" {
		start(&h.commits, store)
	}
	if data, err := config.DirsFrom(h.opts.Env).DataDir(); err != nil {
		h.opts.Log.Error("docs commit loop failed to start", "err", err)
	} else {
		start(&h.docsCommits, config.DocsDir(data))
	}
	h.mu.Unlock()
	for _, s := range loops {
		if err := s.loop.Flush(); err != nil {
			h.opts.Log.Warn("committing down-time store edits failed", "dir", s.dir, "err", err)
		}
	}
	return func() {
		for _, s := range loops {
			s.loop.Stop()
		}
	}
}

// TouchStoreCommits tells the commit loop the store changed.
func (h *Holder) TouchStoreCommits() {
	if loop := h.commits.loop.Load(); loop != nil {
		loop.Touch()
	}
}

// FlushDocsCommits commits the docs folder now, without the quiet period.
func (h *Holder) FlushDocsCommits() error {
	loop := h.docsCommits.loop.Load()
	if loop == nil {
		return errors.New("the docs commit loop is not running")
	}
	return loop.Flush()
}

// CheckStoreCommits asks the commit loops to look for unreported changes. It
// is the poll counterpart of TouchStoreCommits: it only restarts the quiet
// period when the files changed. It is all the docs loop gets: nothing watches
// that folder.
func (h *Holder) CheckStoreCommits() {
	h.commits.check()
	h.docsCommits.check()
}

// ApplyStoreCommits is the reload step that retunes the running commit loops.
func (h *Holder) ApplyStoreCommits(old, next Settings) func() {
	h.commits.apply(old, next)
	h.docsCommits.apply(old, next)
	return nil
}

// configBannerGroup makes each config banner replace the previous one.
const configBannerGroup = "gx-config"

// Banner shows one OS banner and streams it as a config-reloaded event, for
// the TUI to toast at its level.
func (h *Holder) Banner(level, title, body string) {
	go func() {
		if err := h.opts.Notifier.Notify(context.Background(), osnotify.Notification{Title: title, Body: body, Group: configBannerGroup}); err != nil {
			h.opts.Log.Warn("OS banner failed", "title", title, "error", err)
		}
	}()
	h.Toast(level, title, body)
}

// Toast streams the config-reloaded event for the TUI to toast at its level,
// with no OS banner.
func (h *Holder) Toast(level, title, body string) {
	h.opts.Events.PublishEvent(wire.Event{Type: wire.EventConfigReloaded, Level: level, Message: joinBanner(title, body)})
}
