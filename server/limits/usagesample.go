package limits

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/worktree"
	harnesschoice "github.com/elentok/gx/server/harness"
	"github.com/elentok/gx/server/limits/spendlimit"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

const (
	// defaultUsagePoll is slow on purpose: a record is one small file per agent
	// dir and a limit only matters to the next claim.
	defaultUsagePoll = time.Minute
	// Claude's files keep their names so an upgrade loads them; Codex's sit
	// beside them.
	usageSampleFile      = "usage-sample.json"
	usageLiftFile        = "usage-override.json"
	usageSampleFileCodex = "usage-sample-codex.json"
	usageLiftFileCodex   = "usage-override-codex.json"
)

// usageSamples keeps the newest usage record any PTY agent of one harness
// wrote, across all projects. It is persisted in the state dir so a restart
// keeps it.
type usageSamples struct {
	path     string
	liftPath string

	mu     sync.Mutex
	sample *nativerunner.UsageRecord
	// lifted maps a window name to the resets_at the override covers. A window
	// is keyed by its reset, so the next window gates again with no cleanup.
	lifted map[string]int64
}

// openUsageSamples loads the persisted sample and override; a missing or
// unreadable file means none.
func openUsageSamples(stateDir string) *usageSamples {
	return openUsageFiles(stateDir, usageSampleFile, usageLiftFile)
}

func openUsageFiles(stateDir, sampleFile, liftFile string) *usageSamples {
	u := &usageSamples{path: filepath.Join(stateDir, sampleFile), liftPath: filepath.Join(stateDir, liftFile)}
	if data, err := os.ReadFile(u.path); err == nil {
		var rec nativerunner.UsageRecord
		if json.Unmarshal(data, &rec) == nil {
			u.sample = &rec
		}
	}
	if data, err := os.ReadFile(u.liftPath); err == nil {
		_ = json.Unmarshal(data, &u.lifted)
	}
	return u
}

// offer replaces the sample when rec is newer, and persists it.
func (u *usageSamples) offer(rec nativerunner.UsageRecord) (bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.sample != nil && !rec.SeenAt.After(u.sample.SeenAt) {
		return false, nil
	}
	data, err := json.Marshal(rec)
	if err != nil {
		return false, err
	}
	if err := fsutil.WriteFilePrivateAtomic(u.path, data); err != nil {
		return false, err
	}
	u.sample = &rec
	return true, nil
}

// readUsageRecord reads the usage record in an agent dir; ok is false when the
// agent wrote none or it is unreadable.
func readUsageRecord(agentDir string) (nativerunner.UsageRecord, bool) {
	var rec nativerunner.UsageRecord
	data, err := os.ReadFile(filepath.Join(agentDir, nativerunner.UsageFile))
	if err != nil || json.Unmarshal(data, &rec) != nil || rec.SeenAt.IsZero() {
		return rec, false
	}
	return rec, true
}

// scan offers the record read of every agent dir under agentsRoot.
func (u *usageSamples) scan(agentsRoot string, read func(agentDir string) (nativerunner.UsageRecord, bool)) error {
	entries, err := os.ReadDir(agentsRoot)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var errs []error
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if rec, ok := read(filepath.Join(agentsRoot, e.Name())); ok {
			if _, err := u.offer(rec); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// limitWindow returns the unlifted window of the sample at the usage limit
// whose reset is still ahead of now, with its name as the gate wording uses
// it. A window past its reset is not at limit even if no newer sample arrived.
// The first window is preferred when both are at limit.
func (u *usageSamples) limitWindow(now time.Time) (string, *nativerunner.UsageWindow, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, c := range u.atLimitLocked(now) {
		if u.lifted[c.name] != c.w.ResetsAt {
			return c.name, c.w, true
		}
	}
	return "", nil, false
}

type namedWindow struct {
	name string
	w    *nativerunner.UsageWindow
}

// atLimitLocked lists the windows at their limit with a reset still ahead,
// lifted or not, five-hour first.
func (u *usageSamples) atLimitLocked(now time.Time) []namedWindow {
	if u.sample == nil {
		return nil
	}
	var out []namedWindow
	for _, c := range []namedWindow{{"5-hour", u.sample.FiveHour}, {"weekly", u.sample.SevenDay}} {
		if c.w != nil && c.w.UsedPercentage >= nativerunner.UsageLimitPercent && time.Unix(c.w.ResetsAt, 0).After(now) {
			if c.w.Name != "" {
				c.name = c.w.Name
			}
			out = append(out, c)
		}
	}
	return out
}

// lift covers every window now gating until its reset and persists that. It
// returns the lifted window names and the latest reset among them; none means
// nothing was gating.
func (u *usageSamples) lift(now time.Time) ([]string, time.Time, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	next := map[string]int64{}
	for k, v := range u.lifted {
		next[k] = v
	}
	var names []string
	var until int64
	for _, c := range u.atLimitLocked(now) {
		if next[c.name] == c.w.ResetsAt {
			continue
		}
		next[c.name] = c.w.ResetsAt
		names = append(names, c.name)
		until = max(until, c.w.ResetsAt)
	}
	if len(names) == 0 {
		return nil, time.Time{}, nil
	}
	data, err := json.Marshal(next)
	if err != nil {
		return nil, time.Time{}, err
	}
	if err := fsutil.WriteFilePrivateAtomic(u.liftPath, data); err != nil {
		return nil, time.Time{}, err
	}
	u.lifted = next
	return names, time.Unix(until, 0), nil
}

// usageFor is the sample and verdict prefix of a harness; nil for a harness
// with no usage gate.
func (l *Limits) usageFor(agentKind agent.AgentKind) (*usageSamples, string) {
	switch agentKind {
	case agent.AgentClaude:
		return l.usage, wire.VerdictUsagePrefixClaude
	case agent.AgentCodex:
		return l.usageCodex, wire.VerdictUsagePrefixCodex
	}
	return nil, ""
}

// SpendHold holds a new Claude claim while the stored Spend limit is reached.
// Other harnesses are never held by it.
func (l *Limits) SpendHold(agentKind agent.AgentKind, now time.Time) (string, bool) {
	if agentKind != agent.AgentClaude {
		return "", false
	}
	b, on := l.spend.HoldOn(now)
	if !on {
		return "", false
	}
	return spendlimit.HoldVerdict(wire.VerdictUsagePrefixClaude, b), true
}

// UsageGate holds a new claim of a harness while the spend hold is on or one of
// that harness's usage windows is at its limit. Extra usage does not lift the
// windows. The verdict is the whole phrase, like rateLimitVerdict.
func (l *Limits) UsageGate(agentKind agent.AgentKind, now time.Time) (string, bool) {
	if v, held := l.SpendHold(agentKind, now); held {
		return v, true
	}
	samples, prefix := l.usageFor(agentKind)
	if samples == nil {
		return "", false
	}
	name, w, ok := samples.limitWindow(now)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("%s%.0f%% of the %s limit, resets %s", prefix, w.UsedPercentage, name,
		time.Unix(w.ResetsAt, 0).UTC().Format(time.RFC3339)), true
}

// usageOverride lets new claims of a harness start until its gating windows
// reset. It lifts that harness only.
func (l *Limits) usageOverride(now time.Time, agentKind agent.AgentKind) (wire.UsageOverrideResult, error) {
	samples, prefix := l.usageFor(agentKind)
	var names []string
	var until time.Time
	if samples != nil {
		var err error
		if names, until, err = samples.lift(now); err != nil {
			return wire.UsageOverrideResult{}, err
		}
	}
	var spendLifted bool
	var spendUntil time.Time
	if agentKind == agent.AgentClaude {
		var err error
		if spendLifted, spendUntil, err = l.spend.Lift(now); err != nil {
			return wire.UsageOverrideResult{}, err
		}
	}
	if len(names) == 0 && !spendLifted {
		return wire.UsageOverrideResult{Refused: true, Reason: wire.ReasonNotGated,
			Message: fmt.Sprintf("no %s usage window is at its limit", strings.TrimSuffix(prefix, " usage: "))}, nil
	}
	l.events.Publish(wire.EventQueueChanged, "")
	if spendLifted {
		l.throttle.Trigger()
		l.refresher.wake()
		l.releaseAllClaude()
	}
	l.guards.Kick()
	return wire.UsageOverrideResult{Windows: names, Until: until, Spend: spendLifted, SpendUntil: spendUntil}, nil
}

func (l *Limits) overrideWrite(w http.ResponseWriter, r *http.Request) {
	var req wire.UsageOverrideRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	agentKind := harnesschoice.DefaultOrClaude(l.settings.Load().AgentsDefaultHarness)
	if req.Harness != "" {
		agentKind = agent.AgentKind(req.Harness)
		if samples, _ := l.usageFor(agentKind); samples == nil {
			http.Error(w, fmt.Sprintf("harness %q has no usage gate", req.Harness), http.StatusBadRequest)
			return
		}
	}
	res, err := l.usageOverride(time.Now(), agentKind)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, res)
}

// ScanUsage is one scan, for tests.
func (l *Limits) ScanUsage() { l.scanUsage() }

// scanUsage offers every project's PTY agent records to the samples of their
// harness.
func (l *Limits) scanUsage() {
	dirs, err := tickets.ProjectDirs(l.cfg.TicketStore)
	if err != nil {
		l.log.Warn("scan usage", "err", err)
		return
	}
	for _, dir := range dirs {
		project := tickets.ProjectName(dir)
		readCodex := func(agentDir string) (nativerunner.UsageRecord, bool) {
			sample, ok := readCodexSample(l.projects, project, agentDir)
			if !ok {
				return nativerunner.UsageRecord{}, false
			}
			return codexUsageRecord(sample), true
		}
		root := nativerunner.AgentsRoot(l.cfg.StateDir, project)
		if err := l.usage.scan(root, readUsageRecord); err != nil {
			l.log.Warn("scan usage", "root", root, "err", err)
		}
		if err := l.usageCodex.scan(root, readCodex); err != nil {
			l.log.Warn("scan codex usage", "root", root, "err", err)
		}
	}
	if l.cfg.SessionsDir != "" {
		if err := l.usageCodex.scan(l.cfg.SessionsDir, func(sessionDir string) (nativerunner.UsageRecord, bool) {
			sample, ok := readCodexSessionSample(l.projects, sessionDir)
			if !ok {
				return nativerunner.UsageRecord{}, false
			}
			return codexUsageRecord(sample), true
		}); err != nil {
			l.log.Warn("scan codex session usage", "root", l.cfg.SessionsDir, "err", err)
		}
	}
}

// readCodexSample is the usage sample of a Codex agent dir, read from its
// rollout; Codex agents write no usage.json. A dir of another harness has none.
func readCodexSample(reg *projects.Registry, project, agentDir string) (codexsession.UsageSample, bool) {
	d, err := nativerunner.OpenDir(agentDir)
	if err != nil || agentrunner.Kind(d.Meta.Harness) != harness.Codex {
		return codexsession.UsageSample{}, false
	}
	// Meta holds gx's start id; Codex names its rollout by the id the hook saved.
	sessionID := d.Meta.SessionID
	if saved := harness.ReadCodexSessionID(agentDir); saved != "" {
		sessionID = saved
	}
	home, err := agentCodexHome(reg, project, d.Meta)
	if err != nil {
		return codexsession.UsageSample{}, false
	}
	return readCodexUsage(codexsession.LatestUsageIn, home, d.Meta.Cwd, sessionID)
}

// agentCodexHome is the Codex home of a Queue agent: its ticket's, or the
// person's for an agent that is no ticket iteration.
func agentCodexHome(reg *projects.Registry, project string, meta nativerunner.Meta) (string, error) {
	id, ok := worktree.IterationID(meta.Label)
	if !ok || meta.Epic == "" {
		return reg.CodexHome()
	}
	return reg.CodexHomeOf(tickets.Address{Project: project, Epic: meta.Epic, ID: id})
}

// readCodexSessionSample reads an interactive Codex session. Interactive
// session metadata has a different layout from Queue agent metadata.
func readCodexSessionSample(reg *projects.Registry, sessionDir string) (codexsession.UsageSample, bool) {
	var meta struct {
		Harness        agentrunner.Kind `json:"harness"`
		Dir            string           `json:"dir"`
		ConversationID string           `json:"conversation_id"`
	}
	data, err := os.ReadFile(filepath.Join(sessionDir, "meta.json"))
	if err != nil || json.Unmarshal(data, &meta) != nil || meta.Harness != harness.Codex {
		return codexsession.UsageSample{}, false
	}
	sessionID := meta.ConversationID
	if saved := harness.ReadCodexSessionID(sessionDir); saved != "" {
		sessionID = saved
	}
	home, err := reg.CodexHome()
	if err != nil {
		return codexsession.UsageSample{}, false
	}
	return readCodexUsage(codexsession.LatestChatUsageIn, home, meta.Dir, sessionID)
}

func readCodexUsage(
	latest func(home, cwd, sessionID string) (codexsession.UsageSample, bool, error),
	home, cwd, sessionID string,
) (codexsession.UsageSample, bool) {
	sample, ok, err := latest(home, cwd, sessionID)
	if err != nil || !ok || sample.SeenAt.IsZero() {
		return codexsession.UsageSample{}, false
	}
	return sample, true
}

// codexUsageRecord maps a sample's windows onto the two slots of the Claude
// gate: windows up to 5 hours into the first, longer ones into the second, the
// fuller window when two share a slot. Each keeps its own name.
func codexUsageRecord(sample codexsession.UsageSample) nativerunner.UsageRecord {
	rec := nativerunner.UsageRecord{SeenAt: sample.SeenAt}
	for _, w := range sample.Windows {
		slot := &rec.FiveHour
		if w.Minutes > 300 {
			slot = &rec.SevenDay
		}
		if *slot == nil || (*slot).UsedPercentage < w.UsedPercent {
			*slot = &nativerunner.UsageWindow{UsedPercentage: w.UsedPercent, ResetsAt: w.ResetsAt.Unix(), Name: codexWindowName(w.Minutes)}
		}
	}
	return rec
}

// codexWindowName names a window by its length: 300 minutes is "5-hour", 10080
// is "weekly", anything else by its days, hours or minutes.
func codexWindowName(minutes int) string {
	switch {
	case minutes == 300:
		return "5-hour"
	case minutes == 10080:
		return "weekly"
	case minutes%1440 == 0:
		return fmt.Sprintf("%d-day", minutes/1440)
	case minutes%60 == 0:
		return fmt.Sprintf("%d-hour", minutes/60)
	}
	return fmt.Sprintf("%d-minute", minutes)
}

// Run reads the agent records on a slow timer until ctx ends.
func (l *Limits) Run(ctx context.Context) {
	interval := l.cfg.UsagePollInterval
	if interval <= 0 {
		interval = defaultUsagePoll
	}
	l.scanUsage()
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			l.scanUsage()
		}
	}
}
