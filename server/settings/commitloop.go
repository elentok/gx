package settings

import (
	"sync/atomic"

	"github.com/elentok/gx/storecommit"
)

// commitLoop is one folder's commit loop and the setting it pushes to.
type commitLoop struct {
	// loop is nil until it starts; stored under Holder.mu so a reload racing the
	// start is never lost. Atomic so the store watch can touch it without
	// waiting for a reload.
	loop atomic.Pointer[storecommit.Loop]
	// pushRemote is set by Holder.Init, and only read once a loop runs.
	pushRemote func(Settings) string
}

// start runs the commit loop for dir and returns it, or nil when it failed,
// which it logs. The caller holds Holder.mu.
func (c *commitLoop) start(dir string, set Settings, opts Options) *storecommit.Loop {
	loop, err := storecommit.StartWith(dir, storecommit.Options{
		Debounce:   set.storeCommitDebounce(),
		PushRemote: c.pushRemote(set),
		OnError:    func(err error) { opts.Log.Warn("store push failed", "dir", dir, "err", err) },
		Env:        opts.Env,
	})
	if err != nil {
		opts.Log.Error("store commit loop failed to start", "dir", dir, "err", err)
		return nil
	}
	c.loop.Store(loop)
	return loop
}

func (c *commitLoop) check() {
	if loop := c.loop.Load(); loop != nil {
		loop.Check()
	}
}

// apply retunes a running loop when what it runs on changed.
func (c *commitLoop) apply(old, next Settings) {
	loop := c.loop.Load()
	if loop == nil {
		return
	}
	remote := c.pushRemote(next)
	if next.StoreCommitDebounce == old.StoreCommitDebounce && remote == c.pushRemote(old) {
		return
	}
	loop.SetSettings(next.storeCommitDebounce(), remote)
}
