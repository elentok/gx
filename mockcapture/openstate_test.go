package mockcapture

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTouch(t *testing.T) {
	if !Touch(744) || Touch(745) {
		t.Errorf("Touch(744) = %v, Touch(745) = %v, want true and false", Touch(744), Touch(745))
	}
}

func TestStateScript_RefusesAMalformedAnswerEntry(t *testing.T) {
	for _, entry := range []string{`answer: {"a":1}`, "answer:/list", "answer:/list {a}"} {
		_, err := stateScript(StateOpen{Clicks: []string{entry}})
		if err == nil || !strings.Contains(err.Error(), strconv.Quote(entry)) {
			t.Errorf("error = %v, want one that names %q", err, entry)
		}
	}
}

// fakeCLI records the playwright-cli calls. While hang is set, run-code returns
// only after the session was closed, as the real client does.
type fakeCLI struct {
	mu     sync.Mutex
	calls  [][]string
	script string
	// reply is the JSON that run-code returns.
	reply   string
	hang    bool
	running chan struct{}
	closed  chan struct{}
}

func newFakeCLI() *fakeCLI {
	return &fakeCLI{reply: `{"value":7}`, running: make(chan struct{}), closed: make(chan struct{})}
}

func (f *fakeCLI) run(_ string, args ...string) ([]byte, []byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, args)
	f.mu.Unlock()
	switch {
	case slices.Contains(args, "close"):
		close(f.closed)
	case slices.Contains(args, "run-code"):
		file, ok := strings.CutPrefix(args[len(args)-1], "--filename=")
		if ok {
			code, err := os.ReadFile(file)
			if err != nil {
				return nil, nil, err
			}
			f.script = string(code)
		}
		close(f.running)
		if f.hang {
			<-f.closed
			return nil, nil, errors.New("session closed")
		}
		out, err := json.Marshal(map[string]string{"result": f.reply})
		return out, nil, err
	}
	return nil, nil, nil
}

// sessions returns the -s= flag of every call whose words include verb.
func (f *fakeCLI) sessions(verb string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, args := range f.calls {
		if !slices.Contains(args, verb) {
			continue
		}
		for _, arg := range args {
			if name, ok := strings.CutPrefix(arg, "-s="); ok {
				out = append(out, name)
			}
		}
	}
	return out
}

func TestOpenState_OneRunInItsOwnSession(t *testing.T) {
	seen := map[string]bool{}
	for range 2 {
		f := newFakeCLI()
		var got int
		err := OpenState(context.Background(), Browser{Run: f.run, Session: "callers"},
			StateOpen{URL: "http://app.invalid/", Width: 390, Height: 800, Step: "async page => 7"}, &got)
		if err != nil || got != 7 {
			t.Fatalf("OpenState = %d, %v, want 7", got, err)
		}
		runs := f.sessions("run-code")
		if len(runs) != 1 || runs[0] == "callers" || seen[runs[0]] {
			t.Fatalf("run-code sessions = %q, want one new session", runs)
		}
		seen[runs[0]] = true
		if !slices.Equal(f.sessions("open"), runs) || !slices.Equal(f.sessions("close"), runs) {
			t.Errorf("open %q and close %q, want the run's session %q", f.sessions("open"), f.sessions("close"), runs)
		}
		if !strings.Contains(f.script, `"touch":true`) {
			t.Errorf("script was not passed by --filename with its state:\n%s", f.script)
		}
	}
}

func TestOpenState_StopClosesItsSession(t *testing.T) {
	f := newFakeCLI()
	f.hang = true
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	done := make(chan error, 1)
	go func() {
		done <- OpenState(ctx, Browser{Run: f.run}, StateOpen{URL: "u", Width: 800, Height: 600, Step: "s"}, nil)
	}()
	select {
	case <-f.running:
	case err := <-done:
		t.Fatalf("OpenState returned before run-code: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for run-code")
	}
	stop()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the stopped run")
	}
	if closed, runs := f.sessions("close"), f.sessions("run-code"); !slices.Equal(closed, runs) {
		t.Errorf("close %q, want once for %q", closed, runs)
	}
}
