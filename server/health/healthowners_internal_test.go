package health

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/elentok/gx/syshealth"
)

// fakeSessions answers Meta from a map keyed by the session directory's name.
type fakeSessions map[string]SessionMeta

func (f fakeSessions) Meta(dir string) (SessionMeta, error) {
	meta, ok := f[filepath.Base(dir)]
	if !ok {
		return SessionMeta{}, errors.New("no meta")
	}
	return meta, nil
}

func writeSession(t *testing.T, root, id string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, id), 0o755); err != nil {
		t.Fatal(err)
	}
}

// Seam 1: a session without a ticket shows its name, one with a ticket shows
// the ticket, and a holder that sends no start times gives no owner. Pings are
// cached per session run (stories 37 to 39).
func TestSessionOwners(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	for _, id := range []string{"a", "b", "old"} {
		writeSession(t, root, id)
	}
	sessions := fakeSessions{
		"a":   {Name: "scratch"},
		"b":   {Name: "other", Ticket: "gx:foo/03"},
		"old": {Name: "old"},
	}
	pings := map[string]int{}
	ping := func(dir string) ([]syshealth.OwnerKey, error) {
		id := filepath.Base(dir)
		pings[id]++
		switch id {
		case "a":
			return []syshealth.OwnerKey{{PID: 10, StartUnix: 5}, {PID: 11, StartUnix: 6}}, nil
		case "b":
			return []syshealth.OwnerKey{{PID: 20, StartUnix: 7}}, nil
		}
		return nil, errors.New("holder sends no start times")
	}
	s := &Health{cfg: Config{SessionsDir: root}, sessions: sessions}

	for range 2 {
		owners := map[syshealth.OwnerKey]syshealth.Owner{}
		s.addSessionOwners(owners, ping)
		want := map[syshealth.OwnerKey]syshealth.Owner{
			{PID: 10, StartUnix: 5}: {Kind: syshealth.OwnerSession, Name: "scratch"},
			{PID: 11, StartUnix: 6}: {Kind: syshealth.OwnerSession, Name: "scratch"},
			{PID: 20, StartUnix: 7}: {Kind: syshealth.OwnerTicket, Name: "gx:foo/03"},
		}
		if len(owners) != len(want) {
			t.Fatalf("owners = %v, want %v", owners, want)
		}
		for k, o := range want {
			if owners[k] != o {
				t.Errorf("owners[%v] = %v, want %v", k, owners[k], o)
			}
		}
	}
	if pings["a"] != 1 || pings["b"] != 1 {
		t.Errorf("pings = %v, want one per live session run", pings)
	}
}

// ownerProbe is one session with a clock the test moves and a ping it counts.
type ownerProbe struct {
	health   *Health
	sessions fakeSessions
	now      time.Time
	pings    int
	pingErr  error
}

func newOwnerProbe(t *testing.T, exited bool) *ownerProbe {
	t.Helper()
	root := t.TempDir()
	writeSession(t, root, "a")
	p := &ownerProbe{
		sessions: fakeSessions{"a": {Name: "scratch", Exited: exited}},
		now:      time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
	}
	p.health = &Health{cfg: Config{SessionsDir: root}, sessions: p.sessions}
	p.health.ownerCache.now = func() time.Time { return p.now }
	return p
}

// poll moves the clock, reads the owners once and returns how many it found.
func (p *ownerProbe) poll(after time.Duration) int {
	p.now = p.now.Add(after)
	owners := map[syshealth.OwnerKey]syshealth.Owner{}
	p.health.addSessionOwners(owners, func(string) ([]syshealth.OwnerKey, error) {
		p.pings++
		if p.pingErr != nil {
			return nil, p.pingErr
		}
		return []syshealth.OwnerKey{{PID: 10, StartUnix: 5}}, nil
	})
	return len(owners)
}

func (p *ownerProbe) check(t *testing.T, step string, owners, wantOwners, wantPings int) {
	t.Helper()
	if owners != wantOwners || p.pings != wantPings {
		t.Errorf("%s: owners = %d, pings = %d, want %d and %d", step, owners, p.pings, wantOwners, wantPings)
	}
}

func TestSessionOwners_ExitedRunIsPingedOncePerTTL(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		pingErr error
		owners  int
	}{
		"success": {nil, 1},
		"failure": {errors.New("holder is gone"), 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newOwnerProbe(t, true)
			p.pingErr = tc.pingErr
			p.check(t, "first poll", p.poll(0), tc.owners, 1)
			p.check(t, "within the TTL", p.poll(29*time.Second), tc.owners, 1)
			p.check(t, "after the TTL", p.poll(2*time.Second), tc.owners, 2)
			p.check(t, "within the next TTL", p.poll(29*time.Second), tc.owners, 2)
		})
	}
}

func TestSessionOwners_LiveSuccessExpiresOnceExited(t *testing.T) {
	t.Parallel()
	p := newOwnerProbe(t, false)
	p.check(t, "live", p.poll(0), 1, 1)
	p.check(t, "live, long after", p.poll(time.Hour), 1, 1)
	p.sessions["a"] = SessionMeta{Name: "scratch", Exited: true}
	p.pingErr = errors.New("holder is gone")
	p.check(t, "seen exited", p.poll(time.Second), 0, 2)
}

func TestSessionOwners_FreshLiveSuccessLastsOnlyTheTTLAfterExit(t *testing.T) {
	t.Parallel()
	p := newOwnerProbe(t, false)
	p.check(t, "live", p.poll(0), 1, 1)
	p.sessions["a"] = SessionMeta{Name: "scratch", Exited: true}
	p.pingErr = errors.New("holder is gone")
	p.check(t, "exited within the TTL", p.poll(time.Second), 1, 1)
	p.check(t, "exited after the TTL", p.poll(30*time.Second), 0, 2)
}

func TestSessionOwners_LiveFailureIsPingedEveryPoll(t *testing.T) {
	t.Parallel()
	p := newOwnerProbe(t, false)
	p.pingErr = errors.New("not listening yet")
	p.check(t, "first poll", p.poll(0), 0, 1)
	p.check(t, "second poll", p.poll(time.Second), 0, 2)
	p.pingErr = nil
	p.check(t, "listening", p.poll(time.Second), 1, 3)
}

func TestSessionOwners_ExitedFailureIsNotReusedOnceLive(t *testing.T) {
	t.Parallel()
	p := newOwnerProbe(t, true)
	p.pingErr = errors.New("holder is gone")
	p.check(t, "exited", p.poll(0), 0, 1)
	p.sessions["a"] = SessionMeta{Name: "scratch"}
	p.pingErr = nil
	p.check(t, "live", p.poll(time.Second), 1, 2)
}
