package health

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/syshealth"
)

// exitedPingTTL is how long a ping of an exited run answers. A success expires
// too, so a reused pid is not taken for the session's process.
const exitedPingTTL = 30 * time.Second

// ownerCache holds the last holder ping of each session run, so a process read
// does not ping every holder each time.
type ownerCache struct {
	mu      sync.Mutex
	entries map[string]ownerPing
	now     func() time.Time // nil means time.Now
}

type ownerPing struct {
	keys []syshealth.OwnerKey
	err  error
	at   time.Time
}

// answers reports whether the ping still stands. A live run retries a failure at
// once, since a starting holder may not listen yet.
func (p ownerPing) answers(exited bool, now time.Time) bool {
	if exited {
		return now.Sub(p.at) < exitedPingTTL
	}
	return p.err == nil
}

// pingHolder names the pids and start times a session's holder reports. It
// fails when the holder is gone or predates the extended ping.
type pingHolder func(dir string) ([]syshealth.OwnerKey, error)

func dialHolderOwners(dir string) ([]syshealth.OwnerKey, error) {
	c, err := holder.DialHolder(dir)
	if err != nil {
		return nil, err
	}
	var keys []syshealth.OwnerKey
	if start, ok := c.HolderStart(); ok {
		keys = append(keys, syshealth.OwnerKey{PID: c.HolderPID(), StartUnix: start})
	}
	if start, ok := c.ChildStart(); ok {
		keys = append(keys, syshealth.OwnerKey{PID: c.ChildPID(), StartUnix: start})
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("holder sends no start times")
	}
	return keys, nil
}

// healthOwners is the owner map for one process read: tracked runs, live
// sessions and the gx server itself.
func (s *Health) healthOwners(t syshealth.ProcessTable) map[syshealth.OwnerKey]syshealth.Owner {
	owners := serverOwners(t)
	if owners == nil {
		owners = map[syshealth.OwnerKey]syshealth.Owner{}
	}
	s.addRunOwners(owners)
	s.addSessionOwners(owners, dialHolderOwners)
	return owners
}

func (s *Health) addRunOwners(owners map[syshealth.OwnerKey]syshealth.Owner) {
	for _, t := range s.registry.List() {
		runner := s.harness.RunnerForRun(t.Run)
		if runner == nil {
			s.log.Warn("health owners: no runner for run", "address", t.Address, "runner", t.Runner)
			continue
		}
		pids, err := agentrunner.OwnerPIDs(runner, t.Session)
		if err != nil {
			s.log.Warn("health owners: run pids", "address", t.Address, "err", err)
			continue
		}
		for _, p := range pids {
			owners[syshealth.OwnerKey{PID: p.PID, StartUnix: p.Start}] = syshealth.Owner{Kind: syshealth.OwnerTicket, Name: t.Address}
		}
	}
}

func (s *Health) addSessionOwners(owners map[syshealth.OwnerKey]syshealth.Owner, ping pingHolder) {
	s.eachSessionRun(ping, func(_ string, meta SessionMeta, keys []syshealth.OwnerKey) {
		owner := syshealth.Owner{Kind: syshealth.OwnerSession, Name: meta.Name}
		if meta.Ticket != "" {
			owner = syshealth.Owner{Kind: syshealth.OwnerTicket, Name: meta.Ticket}
		}
		for _, k := range keys {
			owners[k] = owner
		}
	})
}

// eachSessionRun calls visit for every session run whose holder answers ping,
// with the run's key (session id and run count) and its owner pids.
func (s *Health) eachSessionRun(ping pingHolder, visit func(key string, meta SessionMeta, keys []syshealth.OwnerKey)) {
	entries, err := os.ReadDir(s.cfg.SessionsDir)
	if err != nil {
		return
	}
	c := &s.ownerCache
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now
	if c.now != nil {
		now = c.now
	}
	seen := map[string]bool{}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(s.cfg.SessionsDir, e.Name())
		meta, err := s.sessions.Meta(dir)
		if err != nil {
			continue
		}
		key := fmt.Sprintf("%s#%d", e.Name(), meta.Run)
		seen[key] = true
		last, ok := c.entries[key]
		if !ok || !last.answers(meta.Exited, now()) {
			last = ownerPing{at: now()}
			last.keys, last.err = ping(dir)
			if c.entries == nil {
				c.entries = map[string]ownerPing{}
			}
			c.entries[key] = last
		}
		if last.err == nil {
			visit(key, meta, last.keys)
		}
	}
	for key := range c.entries {
		if !seen[key] {
			delete(c.entries, key)
		}
	}
}
