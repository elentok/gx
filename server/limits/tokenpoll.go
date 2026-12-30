package limits

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/designstats"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/migrations"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/spendcollect"
	"github.com/elentok/gx/spendstore"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tokenledger"
	"github.com/elentok/gx/transcript"
)

// DefaultPoll is the poll interval of the budget and the token ledger when
// their config leaves it unset.
const DefaultPoll = 30 * time.Second

// TokenHost is what the token poll reads from the root.
type TokenHost interface {
	// Snapshot is the ticket index's snapshot.
	Snapshot() wire.Snapshot
	// Sessions lists the interactive sessions.
	Sessions() ([]InteractiveSession, error)
	// OnMapEpic reports whether address is on a map epic.
	OnMapEpic(address string) bool
	// BudgetIteration is the live iteration of address as its runner sees it.
	BudgetIteration(address string) (wire.IterationInfo, bool)
	// MigrationsDone closes once the migrations end, passed or failed.
	MigrationsDone() <-chan struct{}
}

// InteractiveSession is the part of a session's meta the token poll reads.
type InteractiveSession struct {
	ID             string
	Harness        string
	Project        string
	Dir            string
	Ticket         string
	Flow           tickets.Flow
	ConversationID string
	Stopped        bool
	Exit           string
}

// TokenReader reads a session's cumulative tokens and dollars.
type TokenReader func(ref metrics.SessionRef) (tokens int64, cost float64, err error)

// transcriptSig is what an idle session keeps unchanged: its transcript's size
// and mtime, and those of its subagent transcripts.
type transcriptSig struct {
	size  int64
	mtime time.Time
	subs  string
}

// tokenPoller holds the poll's caches. New must make polled; the zero value of
// every other field works.
type tokenPoller struct {
	// polled is closed by the first finished poll.
	polled     chan struct{}
	polledOnce sync.Once

	mu      sync.Mutex
	read    TokenReader
	sigs    map[string]transcriptSig // session key -> last polled signature
	rollout map[string]string        // Codex session id -> rollout path
	groups  map[string]string        // interactive session key -> group, fixed at first sight
	// recovered is set once the start-up recovery scan of every transcript ran.
	recovered bool
	// claudeFP and rolloutFP (the Codex rollout fingerprint) are the fingerprints
	// of the last collection that succeeded. An equal fingerprint skips that
	// collection. Empty means none ran.
	claudeFP, rolloutFP string
	// stores is what both collections read from the ticket stores. Only the
	// poll goroutine uses it.
	stores migrations.EvidenceCache
	// designs keeps the parsed Design transcripts between collections.
	designs designstats.Cache
	// codex is the evidence of the last Codex collection that succeeded. Only
	// the poll goroutine uses it.
	codex codexEvidenceCache
	// evidence and collectClaudeFn replace the real calls in tests.
	evidence        func(config.Dirs, []string) (map[string]string, spendcollect.ProjectEvidence)
	collectClaudeFn func(migrations.ClaudeCollect) (migrations.ClaudeCollectResult, error)
}

// tokenSession is one iteration session to meter.
type tokenSession struct {
	key       string // ledger key: address@session
	project   string
	group     string
	harness   string
	ref       metrics.SessionRef
	codexHome string // home of a Codex session's rollout
	path      string // transcript or rollout whose change means new usage
}

func (l *Limits) readTokens(ts tokenSession) (int64, float64, error) {
	if f := l.tokenPoll.read; f != nil {
		return f(ts.ref)
	}
	homes := metrics.SessionHomes{Codex: ts.codexHome}
	homes.Claude, _ = l.projects.EnvHome()
	return metrics.SessionsTotals(homes, []metrics.SessionRef{ts.ref})
}

// tokenSessionOf resolves address's live iteration session, false when it has
// none yet. typ is the ticket's type, "" when the caller only wants the path.
func (l *Limits) tokenSessionOf(address, typ string) (tokenSession, bool) {
	a, err := tickets.ParseAddress(address, tickets.AddressContext{})
	if err != nil {
		return tokenSession{}, false
	}
	group := tokenledger.GroupQueue
	switch {
	case typ == string(schema.TypeJudge):
		group = tokenledger.GroupJudge
	case a.Epic == tickets.OneOffsEpic:
		group = tokenledger.GroupOneOff
	}
	label, _, worktree := worktree.IterationIdentity(a.Epic, a.ID, l.projects.WorktreeDir(a.Project))
	agentDir := filepath.Join(nativerunner.AgentsRoot(l.cfg.StateDir, a.Project), label)
	run, _ := l.registry.RunOf(address)
	codex := IsCodexRun(run)
	// A judge runs outside the iteration worktree, and Codex matches its rollout
	// by cwd.
	cwd := worktree
	if d, err := nativerunner.OpenDir(agentDir); err == nil {
		codex = codex || agentrunner.Kind(d.Meta.Harness) == harness.Codex
		if d.Meta.Cwd != "" {
			cwd = d.Meta.Cwd
		}
	}
	ts := tokenSession{project: a.Project, group: group}
	if codex {
		id := harness.ReadCodexSessionID(agentDir)
		home, err := l.projects.CodexHomeOf(a)
		if id == "" || err != nil {
			return tokenSession{}, false
		}
		path, ok := l.rolloutPath(home, id)
		if !ok {
			return tokenSession{}, false
		}
		ts.harness, ts.path, ts.codexHome = string(harness.Codex), path, home
		ts.ref = metrics.SessionRef{Agent: agent.AgentCodex, Cwd: cwd, SessionID: id}
	} else {
		it, ok := l.tokenHost.BudgetIteration(address)
		home, err := l.projects.EnvHome()
		if !ok || it.Session == "" || err != nil {
			return tokenSession{}, false
		}
		ts.harness, ts.path = string(harness.Claude), transcript.PathIn(home, it.Worktree, it.Session)
		ts.ref = metrics.SessionRef{Agent: agent.AgentClaude, Cwd: it.Worktree, SessionID: it.Session}
	}
	ts.key = address + "@" + ts.ref.SessionID
	return ts, true
}

// CodexIteration is address's live Codex session, resolved as the token poll
// does: Agent, Session and the Worktree its rollout names as cwd.
func (l *Limits) CodexIteration(address string) (wire.IterationInfo, bool) {
	ts, ok := l.tokenSessionOf(address, "")
	if !ok || ts.ref.Agent != agent.AgentCodex {
		return wire.IterationInfo{}, false
	}
	return wire.IterationInfo{Address: address, Agent: ts.harness, Session: ts.ref.SessionID, Worktree: ts.ref.Cwd}, true
}

// rolloutPath finds a Codex rollout once; the lookup walks the sessions tree.
func (l *Limits) rolloutPath(home, id string) (string, bool) {
	p := &l.tokenPoll
	p.mu.Lock()
	path, ok := p.rollout[id]
	p.mu.Unlock()
	if ok {
		return path, true
	}
	path, ok, err := codexsession.RolloutPathIn(home, id)
	if err != nil || !ok {
		return "", false
	}
	p.mu.Lock()
	if p.rollout == nil {
		p.rollout = map[string]string{}
	}
	p.rollout[id] = path
	p.mu.Unlock()
	return path, true
}

// changed reports whether the session's files differ from the last poll, and
// remembers the new signature.
func (p *tokenPoller) changed(ts tokenSession) bool {
	sig, ok := signatureOf(ts.path)
	if !ok {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if old, seen := p.sigs[ts.key]; seen && old == sig {
		return false
	}
	if p.sigs == nil {
		p.sigs = map[string]transcriptSig{}
	}
	p.sigs[ts.key] = sig
	return true
}

// PollTokensAt adds every live iteration's token and dollar change since its
// last poll to the day of now in the token ledger. A session seen for the first
// time only stores its total.
func (l *Limits) PollTokensAt(now time.Time) {
	day := now.Format(tokenledger.DayLayout)
	groups := map[string]string{}
	for _, t := range l.tokenHost.Snapshot().Tickets {
		if t.Status != "claimed" && !l.registry.Has(t.Address) {
			continue
		}
		if ts, ok := l.tokenSessionOf(t.Address, t.Type); ok {
			groups[ts.ref.SessionID] = ts.group
			l.pollSession(ts, day)
		}
	}
	l.pollInteractiveTokens(day, groups)
	collectClaude(l, now)
	collectCodex(l, groups)
	l.tokenPoll.polledOnce.Do(func() { close(l.tokenPoll.polled) })
}

// FirstTokenPoll closes once the first PollTokensAt has finished.
func (l *Limits) FirstTokenPoll() <-chan struct{} { return l.tokenPoll.polled }

// collectCodex writes every Codex rollout on the machine to the spend store.
// groups names the gx sessions' root thread ids; any other root is Other.
// An idle rollout costs a stat, and a rollout is counted once per request id,
// so a stopped server catches up on the next poll.
func collectCodex(l *Limits, groups map[string]string) {
	home, err := l.projects.CodexHome()
	if err != nil || home == "" {
		return
	}
	// An idle tick stats the rollouts and the attribution inputs and stops. The
	// fingerprints are taken before the work, so a change during it is seen next
	// tick. A grown rollout alone reuses the cached evidence and skips the rewrites.
	p := &l.tokenPoll
	dirs := config.DirsFrom(l.env)
	rfp := codexRolloutFingerprint(home)
	var roots []string
	if l.cfg.TicketStore != "" {
		if roots, err = tickets.ProjectDirs(l.cfg.TicketStore); err != nil {
			l.log.Error("list projects for codex evidence", "err", err)
			return // the next tick retries
		}
	}
	efp := codexEvidenceFingerprint(p.stores.Refresh(dirs, roots), groups)
	p.mu.Lock()
	rolloutChanged := p.rolloutFP != rfp
	evidence := p.evidence
	p.mu.Unlock()
	if evidence == nil {
		evidence = p.stores.CodexSpendEvidence
	}
	var build func() (map[string]string, spendcollect.ProjectEvidence)
	if l.cfg.TicketStore != "" {
		build = func() (map[string]string, spendcollect.ProjectEvidence) { return evidence(dirs, roots) }
	}
	ev, evidenceChanged := p.codex.Refresh(efp, groups, build)
	if !rolloutChanged && !evidenceChanged {
		return
	}
	st, err := spendstore.Open(filepath.Join(l.cfg.StateDir, spendstore.FileName))
	if err != nil {
		l.log.Error("open spend store", "err", err)
		return
	}
	defer st.Close()
	if err := spendcollect.FillCodex(home, st, time.Local, ev.groups, ev.projects); err != nil {
		l.log.Error("collect codex usage", "err", err)
		return
	}
	if evidenceChanged && !rewriteCodex(l, st, ev) {
		return // the next tick retries
	}
	p.mu.Lock()
	p.rolloutFP = rfp
	p.mu.Unlock()
	p.codex.Commit(ev)
}

// rewriteCodex applies changed evidence to the stored Codex records. It runs
// every rewrite, and reports false when one failed.
func rewriteCodex(l *Limits, st *spendstore.Store, ev codexEvidence) bool {
	ok := true
	if err := spendcollect.RewriteCodexGroups(st, ev.groups); err != nil {
		l.log.Error("rewrite codex groups", "err", err)
		ok = false
	}
	if err := spendcollect.RewriteCodexProjects(st, ev.projects); err != nil {
		l.log.Error("rewrite codex projects", "err", err)
		ok = false
	}
	if err := spendcollect.RewriteCodexSteps(st, ev.projects); err != nil {
		l.log.Error("rewrite codex steps", "err", err)
		ok = false
	}
	return ok
}

// collectClaude feeds the corrected response-level store. The transcripts are
// reread only when a file changed (or on the first tick after a start, which
// is the recovery scan); an idle tick only extends the observed interval.
func collectClaude(l *Limits, now time.Time) {
	dirs := config.DirsFrom(l.env)
	var roots []string
	var err error
	if l.cfg.TicketStore != "" {
		if roots, err = tickets.ProjectDirs(l.cfg.TicketStore); err != nil {
			l.log.Error("list projects for claude collection", "err", err)
			return
		}
	}
	p := &l.tokenPoll
	home, err := dirs.Home()
	if err != nil {
		l.log.Error("collect claude usage", "err", err)
		return
	}
	// Taken before the read: an append during it shows next tick.
	fp := claudeFingerprint(home)
	p.mu.Lock()
	full := !p.recovered
	unchanged := !full && p.claudeFP == fp
	collect := p.collectClaudeFn
	p.mu.Unlock()
	if collect == nil {
		collect = migrations.CollectClaude
	}
	interval := l.cfg.TokenPollInterval
	if interval <= 0 {
		interval = DefaultPoll
	}
	_, err = collect(migrations.ClaudeCollect{
		Dirs: dirs, Roots: roots, StateDir: l.cfg.StateDir, Now: now, Interval: interval, Full: full, Unchanged: unchanged,
		Cache: &p.stores, Designs: &p.designs,
	})
	if err != nil {
		l.log.Error("collect claude usage", "err", err)
		return
	}
	p.mu.Lock()
	p.recovered, p.claudeFP = true, fp
	p.mu.Unlock()
}

// pollSession adds one session's change since its last poll to the ledger.
func (l *Limits) pollSession(ts tokenSession, day string) {
	if !l.tokenPoll.changed(ts) {
		return
	}
	tokens, cost, err := l.readTokens(ts)
	if err != nil {
		return
	}
	cur := tokenledger.Seen{Tokens: tokens, Dollars: cost}
	prev, seen, err := l.tokens.Seen(ts.key)
	if err != nil {
		l.log.Error("read token ledger", "err", err)
		return
	}
	// A first-seen session adds nothing; it only sets its seen total.
	d := tokenledger.Delta{Key: tokenledger.Key{Day: day, Project: ts.project, Group: ts.group, Harness: ts.harness}}
	if seen {
		d.Tokens, d.Dollars = max(tokens-prev.Tokens, 0), max(cost-prev.Dollars, 0)
		// Tokens with no dollars were stored before Codex had prices: this cost
		// covers the whole past of the session, not what is new.
		if ts.harness == string(harness.Codex) && prev.Dollars == 0 && prev.Tokens > 0 {
			d.Dollars = 0
		}
	}
	if err := l.tokens.Record(d, ts.key, cur); err != nil {
		l.log.Error("save token ledger", "err", err)
	}
}

// pollInteractiveTokens meters every live interactive session. Its group is
// fixed at first sight: Design when its Session ticket is on a map, else Chat.
func (l *Limits) pollInteractiveTokens(day string, groups map[string]string) {
	infos, err := l.tokenHost.Sessions()
	if err != nil {
		l.log.Error("list sessions for token poll", "err", err)
		return
	}
	for _, m := range infos {
		if m.Stopped || m.Exit != "" || m.ConversationID == "" {
			continue
		}
		ts, ok := l.interactiveTokenSession(m)
		if ok {
			groups[m.ConversationID] = ts.group
			l.pollSession(ts, day)
		}
	}
}

func (l *Limits) interactiveTokenSession(m InteractiveSession) (tokenSession, bool) {
	ts := tokenSession{
		key:     "session/" + m.ID + "@" + m.ConversationID,
		project: m.Project,
		harness: m.Harness,
		ref:     metrics.SessionRef{Agent: agent.AgentFor(m.Harness), Cwd: m.Dir, SessionID: m.ConversationID, AnyFolder: true},
	}
	if agentrunner.Kind(m.Harness) == harness.Codex {
		home, err := l.projects.CodexHome()
		if err != nil {
			return tokenSession{}, false
		}
		path, ok := l.rolloutPath(home, m.ConversationID)
		if !ok {
			return tokenSession{}, false
		}
		ts.path, ts.codexHome = path, home
	} else {
		home, err := l.projects.EnvHome()
		if err != nil {
			return tokenSession{}, false
		}
		ts.path = transcript.Resolve(transcript.PathIn(home, m.Dir, m.ConversationID))
	}
	ts.group = l.tokenPoll.groupOf(ts.key, func() string {
		if m.Flow == tickets.FlowTriage {
			return tokenledger.GroupTriage
		}
		if m.Ticket != "" && l.tokenHost.OnMapEpic(m.Ticket) {
			return tokenledger.GroupDesign
		}
		return tokenledger.GroupChat
	})
	return ts, true
}

// groupOf returns key's group, computing it once.
func (p *tokenPoller) groupOf(key string, compute func() string) string {
	p.mu.Lock()
	if g, ok := p.groups[key]; ok {
		p.mu.Unlock()
		return g
	}
	p.mu.Unlock()
	g := compute()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.groups == nil {
		p.groups = map[string]string{}
	}
	p.groups[key] = g
	return g
}

// KeepTokensPolled polls once the migrations end, passed or failed: the ledger
// backfill is a migration step, and a poll before it would stamp a first live
// day that makes the step skip days.
func (l *Limits) KeepTokensPolled(ctx context.Context) {
	select {
	case <-l.tokenHost.MigrationsDone():
	case <-ctx.Done():
		return
	}
	interval := l.cfg.TokenPollInterval
	if interval <= 0 {
		interval = DefaultPoll
	}
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			l.PollTokensAt(time.Now())
		}
	}
}

// SetCodexEvidence swaps how the Codex collection learns the gx attribution of
// each rollout. For tests that count the calls.
func (l *Limits) SetCodexEvidence(f func(config.Dirs, []string) (map[string]string, spendcollect.ProjectEvidence)) {
	l.tokenPoll.mu.Lock()
	defer l.tokenPoll.mu.Unlock()
	l.tokenPoll.evidence = f
}

// SetClaudeCollect swaps the Claude collection. For tests that watch its calls.
func (l *Limits) SetClaudeCollect(f func(migrations.ClaudeCollect) (migrations.ClaudeCollectResult, error)) {
	l.tokenPoll.mu.Lock()
	defer l.tokenPoll.mu.Unlock()
	l.tokenPoll.collectClaudeFn = f
}

// SetTokensOf swaps how a session's cumulative tokens and cost are read.
func (l *Limits) SetTokensOf(f TokenReader) { l.tokenPoll.read = f }

// AddLedgerTokens writes a live delta straight into the token ledger.
func (l *Limits) AddLedgerTokens(d tokenledger.Delta) error { return l.tokens.Add(d) }

// TokenTranscriptPath is the file whose change makes the token poll read
// address's session; false when the ticket has no live session.
func (l *Limits) TokenTranscriptPath(address string) (string, bool) {
	ts, ok := l.tokenSessionOf(address, "")
	return ts.path, ok
}

// signatureOf stats the transcript and its subagent transcripts. ok is false
// when the transcript does not exist yet.
func signatureOf(path string) (transcriptSig, bool) {
	fi, err := os.Stat(path)
	if err != nil {
		return transcriptSig{}, false
	}
	sig := transcriptSig{size: fi.Size(), mtime: fi.ModTime()}
	subs, _ := filepath.Glob(filepath.Join(strings.TrimSuffix(path, ".jsonl"), "subagents", "*.jsonl"))
	var b strings.Builder
	for _, f := range subs {
		if fi, err := os.Stat(f); err == nil {
			b.WriteString(f + "|" + fi.ModTime().String() + "|" + strconv.FormatInt(fi.Size(), 10) + ";")
		}
	}
	sig.subs = b.String()
	return sig, true
}
