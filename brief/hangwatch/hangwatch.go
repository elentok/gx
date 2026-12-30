// Package hangwatch finds a test that runs too long in a `go test -json` stream.
package hangwatch

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/brief/gooutput"
)

// event is the part of a `go test -json` event the watcher reads.
type event struct {
	Action  string
	Package string
	Test    string
	Output  string
	// HangKill is the limit, on the appended events only. go never writes it,
	// so a test that prints the same words cannot fake a hang kill.
	HangKill string `json:",omitempty"`
}

// Watcher reads the `go test -json` stream as it is written and reports the
// first test running longer than limit. Each test has its own clock, as
// parallel tests overlap; a paused one restarts its clock at "cont".
type Watcher struct {
	limit time.Duration

	mu      sync.Mutex
	partial []byte
	started map[key]time.Time
	// parents are tests that have started a subtest. They keep running while
	// their parallel subtests queue for a slot, so only the subtests are timed.
	parents map[key]bool
	hung    *key
	stop    chan struct{}
}

type key struct{ pkg, test string }

// New returns a Watcher that flags a test running longer than limit.
func New(limit time.Duration) *Watcher {
	return &Watcher{limit: limit, started: map[key]time.Time{}, parents: map[key]bool{}, stop: make(chan struct{})}
}

// Stop is closed when a test passes the limit.
func (h *Watcher) Stop() <-chan struct{} { return h.stop }

// Write takes the next bytes of the stream.
func (h *Watcher) Write(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.partial = append(h.partial, p...)
	for {
		i := bytes.IndexByte(h.partial, '\n')
		if i < 0 {
			return len(p), nil
		}
		h.event(h.partial[:i])
		h.partial = h.partial[i+1:]
	}
}

func (h *Watcher) event(line []byte) {
	var ev event
	if len(line) == 0 || line[0] != '{' || json.Unmarshal(line, &ev) != nil {
		return
	}
	if ev.Test == "" {
		// A package that panics ends with its other tests never reporting.
		if ev.Action == "pass" || ev.Action == "fail" {
			maps.DeleteFunc(h.started, func(k key, _ time.Time) bool { return k.pkg == ev.Package })
		}
		return
	}
	k := key{ev.Package, ev.Test}
	for i := strings.LastIndexByte(ev.Test, '/'); i > 0; i = strings.LastIndexByte(ev.Test[:i], '/') {
		h.parents[key{ev.Package, ev.Test[:i]}] = true
	}
	switch ev.Action {
	case "run", "cont":
		h.started[k] = time.Now()
	case "pause", "pass", "fail", "skip":
		delete(h.started, k)
	}
}

// Watch closes the stop channel when a test passes the limit, until done closes.
func (h *Watcher) Watch(done <-chan struct{}) {
	tick := time.NewTicker(max(h.limit/10, 20*time.Millisecond))
	defer tick.Stop()
	for {
		select {
		case <-done:
			return
		case <-tick.C:
			if h.check(time.Now()) {
				return
			}
		}
	}
}

func (h *Watcher) check(now time.Time) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	var oldest *key
	var at time.Time
	for k, t := range h.started {
		if !h.parents[k] && now.Sub(t) > h.limit && (oldest == nil || t.Before(at)) {
			k := k
			oldest, at = &k, t
		}
	}
	if oldest == nil {
		return false
	}
	h.hung = oldest
	close(h.stop)
	return true
}

// Killed reports whether a hang kill ended the run that printed out. The kill's
// events come after the goroutine dump, so a reader of the dump asks first.
func Killed(out []byte) bool {
	out = bytes.TrimRight(out, "\n")
	var ev event
	return json.Unmarshal(out[bytes.LastIndexByte(out, '\n')+1:], &ev) == nil && ev.HangKill != ""
}

// KilledLines are the events appended to a killed run's output, so that Parse
// names the hung test like any failed one. The interrupted test never reports.
func (h *Watcher) KilledLines() []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.hung == nil {
		return nil
	}
	k := *h.hung
	msg := fmt.Sprintf("%s%s ran longer than %s and was killed\n", gooutput.HungPrefix, k.test, h.limit)
	var b bytes.Buffer
	for _, ev := range []event{{Action: "output", Output: msg}, {Action: "fail"}} {
		ev.Package, ev.Test, ev.HangKill = k.pkg, k.test, h.limit.String()
		line, _ := json.Marshal(ev)
		b.Write(append(line, '\n'))
	}
	return b.Bytes()
}
