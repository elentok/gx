package harness

import (
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/elentok/gx/backgroundtask"
	"github.com/elentok/gx/transcript"
)

// Claude pid status file values. No status yet means claude is starting.
const (
	ClaudeStarting = ""
	ClaudeBusy     = "busy"
	// ClaudeShell is idle with a background task running.
	ClaudeShell   = "shell"
	ClaudeIdle    = "idle"
	ClaudeWaiting = "waiting"
)

// The waitingFor values that aren't a question: a permission prompt, and an
// open slash picker such as /model.
const (
	claudePermissionPrompt = "permission prompt"
	claudeDialogOpen       = "dialog open"
)

// pidStatusPoll is how often the watcher rereads claude's pid status file.
const pidStatusPoll = 100 * time.Millisecond

// transcriptSearchCap is the longest gap between searches for a transcript
// that isn't there yet.
const transcriptSearchCap = 5 * time.Second

// PidStatus is what gx reads from claude's pid status file. WaitingFor is
// set only while Status is waiting.
type PidStatus struct {
	Status     string `json:"status,omitempty"`
	WaitingFor string `json:"waitingFor,omitempty"`
}

// ParsePidStatus parses the contents of claude's pid status file.
func ParsePidStatus(data []byte) (PidStatus, error) {
	var s PidStatus
	err := json.Unmarshal(data, &s)
	return s, err
}

// ClaudeSessionsDirIn is where claude writes its pid status files: under
// CLAUDE_CONFIG_DIR when set, as claude itself resolves it, else ~/.claude.
// HOME and CLAUDE_CONFIG_DIR come from env (KEY=VALUE entries, the last one of
// a key wins). Nil env means the process env.
func ClaudeSessionsDirIn(env []string) (string, error) {
	dir, _, err := claudeConfigDirs(env)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "sessions"), nil
}

// ClaudeProjectsDirIn is where claude writes its transcripts, resolved like
// ClaudeSessionsDirIn.
func ClaudeProjectsDirIn(env []string) (string, error) {
	dir, _, err := claudeConfigDirs(env)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "projects"), nil
}

// LookupEnv returns key from env, or from the process env when env is nil.
func LookupEnv(env []string, key string) string {
	if env == nil {
		return os.Getenv(key)
	}
	value := ""
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			value = v
		}
	}
	return value
}

// claudeConfigDirs returns claude's config dir and the dir that holds its
// global .claude.json: the same dir under CLAUDE_CONFIG_DIR, else ~/.claude and
// the home dir.
func claudeConfigDirs(env []string) (configDir, globalDir string, err error) {
	if dir := LookupEnv(env, "CLAUDE_CONFIG_DIR"); dir != "" {
		return dir, dir, nil
	}
	home := LookupEnv(env, "HOME")
	if env == nil {
		if home, err = os.UserHomeDir(); err != nil {
			return "", "", err
		}
	} else if home == "" {
		return "", "", errors.New("HOME is not set in the env")
	}
	return filepath.Join(home, ".claude"), home, nil
}

// PidWatcher follows one claude's pid status file, counting its status
// changes as turns, its OSC 7501 reports and its transcript's rate limits. It
// is the claude harness's Watcher.
type PidWatcher struct {
	// path is the spawned pid's file until a descendant's is found.
	path        string
	pid         int
	sessionsDir string
	projectsDir string
	// notBefore is the earliest startedAt, in Unix ms, of a file to trust.
	notBefore int64
	// startup reports a pre-session dialog on screen; nil sees none.
	startup func() bool
	// menu reports claude's usage limit menu on screen; nil sees none.
	menu func() bool
	now  func() time.Time
	find func(projectsDir, conversationID string) ([]string, error)
	// parents maps each running pid to its parent pid.
	parents func() (map[int]int, error)

	// found latches once a trusted file is read; the search stops there.
	found bool
	// descendant is the search for the file of a claude that a wrapper on
	// PATH runs below the spawned pid. Only poll touches it.
	descendant struct {
		// rejected are pids whose fresh file is not ours.
		rejected   map[int]bool
		searchGap  time.Duration
		nextSearch time.Time
	}

	// poll alone touches the transcript cache.
	transcript struct {
		conversationID, path string
		size                 int64
		// bgSize is the size the background cross-check last read; -1 reads again.
		bgSize       int64
		bgValidUntil time.Time
		// A session left idle with no prompt never writes its transcript, so
		// the search for it backs off rather than globbing every poll.
		searchID   string
		searchGap  time.Duration
		nextSearch time.Time
	}

	mu sync.Mutex
	// askDir is the holder's state dir, where hooks leave ask-holds markers.
	askDir string
	live   pidState
	// held, while set, is what state reports in place of the live status.
	held     *pidState
	onChange func()
	log      *slog.Logger
	// disagreeLogged latches the one stale-shell log line per session.
	disagreeLogged bool
	// readyPidAt and readyOSCAt are when those signals first showed the input
	// ready; ready latches the signal Ready reported first.
	readyPidAt, readyOSCAt time.Time
	ready                  ReadySignal
}

type pidState struct {
	seen           bool
	last           PidStatus
	conversationID string
	turn           int
	// stamp is the pid file's statusUpdatedAt; it is not part of PidStatus,
	// which crosses the holder protocol.
	stamp int64
	// missedTurns counts turns that ended between two polls.
	missedTurns int
	// program is the last OSC 7501 report, nil before one or after clear.
	program *ProgramReport
	// rateLimit is the limit the transcript still shows (transcript.LastLimit).
	// Turn signals never end it: a limited turn's own busy or working report
	// can arrive after its limit line.
	rateLimit *transcript.APIError
	// bgStale is a `shell` that the transcript showed no task for.
	bgStale bool
	// askHeld is a gx hook holding Claude's question dialog for the web.
	askHeld bool
	// menu is the usage limit menu on screen under a `dialog open`.
	menu bool
}

// DialogOpen reports claude waiting on a dialog of its own, such as a picker.
func (s PidStatus) DialogOpen() bool {
	return s.Status == ClaudeWaiting && s.WaitingFor == claudeDialogOpen
}

// pidStartSlack is how far before the spawn claude's startedAt may fall and
// still be this claude's: covers clock rounding, not a reused pid.
const pidStartSlack = 2 * time.Second

// newPidWatcher ignores a file whose startedAt is before spawned: a claude
// that crashed left it, and the OS has since reused its pid.
// The transcripts are a sibling of sessionsDir, under the same config dir.
func newPidWatcher(sessionsDir string, pid int, spawned time.Time) *PidWatcher {
	w := &PidWatcher{
		path:        filepath.Join(sessionsDir, strconv.Itoa(pid)+".json"),
		pid:         pid,
		sessionsDir: sessionsDir,
		projectsDir: filepath.Join(filepath.Dir(sessionsDir), "projects"),
		notBefore:   spawned.Add(-pidStartSlack).UnixMilli(),
		now:         time.Now,
		log:         slog.Default(),
		find:        transcript.FindByIDIn,
		parents:     processParents,
	}
	w.transcript.bgSize = -1
	return w
}

// watch polls the file until stop closes.
func (w *PidWatcher) watch(stop <-chan struct{}) {
	tick := time.NewTicker(pidStatusPoll)
	defer tick.Stop()
	for {
		w.poll()
		select {
		case <-stop:
			return
		case <-tick.C:
		}
	}
}

// poll keeps the last status when the file is gone or half-written: claude
// deletes it on a clean exit and rewrites it in place.
func (w *PidWatcher) poll() {
	w.pollAsk()
	f, ok := w.read(w.path)
	if !ok && !w.found {
		var path string
		if path, f, ok = w.findDescendant(); ok {
			w.path = path
		}
	}
	if !ok {
		return
	}
	w.found = true
	s := f.PidStatus
	// Before the new status shows, so a new turn never shows the limit its own
	// prompt ended.
	limitChanged := w.pollTranscript(f.SessionID)
	// Read on every poll of an open dialog: claude may draw it after the pid
	// file write, and a watch stream recomputes only on an announced change.
	menu := s.DialogOpen() && w.menu != nil && w.menu()
	w.mu.Lock()
	changed := !w.live.seen || s != w.live.last || f.SessionID != w.live.conversationID || menu != w.live.menu
	w.live.menu = menu
	// last starts as ClaudeStarting. The move from starting to idle is
	// claude's startup, not a turn: a real claude writes no status or idle
	// at launch and busy only after a prompt (docs/research/test-launch-baseline.md,
	// "Observed: real claude at launch"). A first read of busy, shell or
	// waiting still counts: a turn a poll missed.
	// A new sessionId (/clear) is a turn a poll could not otherwise see.
	newSession := w.live.conversationID != "" && f.SessionID != w.live.conversationID
	startup := w.live.last.Status == ClaudeStarting && s.Status == ClaudeIdle
	// shell to idle only ends a background wait. Counted, it passes for the
	// start of a prompt whose Enter was lost, and nobody presses it again.
	waitEnded := w.live.last.Status == ClaudeShell && s.Status == ClaudeIdle
	// A turn that began and ended between two polls leaves idle, idle, with
	// only claude's own stamp moved.
	missed := w.live.last.Status == ClaudeIdle && s.Status == ClaudeIdle && !newSession &&
		w.live.stamp != 0 && f.StatusUpdatedAt != 0 && f.StatusUpdatedAt != w.live.stamp
	if (s.Status != w.live.last.Status && !startup && !waitEnded) || newSession || missed {
		w.live.turn++
	}
	if missed {
		w.live.missedTurns++
		changed = true
	}
	w.live.stamp = f.StatusUpdatedAt
	w.live.seen, w.live.last, w.live.conversationID = true, s, f.SessionID
	if s.Status == ClaudeIdle && w.readyPidAt.IsZero() {
		w.readyPidAt = w.now()
	}
	w.mu.Unlock()
	if changed || limitChanged {
		w.changed()
	}
	w.pollBackground(f.SessionID)
}

// SetAskDir names the state dir whose ask-holds markers mean a question is held.
func (w *PidWatcher) SetAskDir(dir string) {
	w.mu.Lock()
	w.askDir = dir
	w.mu.Unlock()
}

// pollAsk reads the hook marker, announcing an edge.
func (w *PidWatcher) pollAsk() {
	w.mu.Lock()
	dir := w.askDir
	w.mu.Unlock()
	if dir == "" {
		return
	}
	held := askHeld(dir)
	w.mu.Lock()
	edge := held != w.live.askHeld
	w.live.askHeld = held
	w.mu.Unlock()
	if edge {
		w.changed()
	}
}

// pollBackground cross-checks a pid-file `shell` against the transcript: a
// transcript that reads cleanly with no outstanding task clears it as stale
// (backgroundtask.Resolve decides), logged once per session. The read happens
// only while the pid file says shell, when the transcript grows or the
// previous reading can age out.
func (w *PidWatcher) pollBackground(conversationID string) {
	t := &w.transcript
	w.mu.Lock()
	shell := w.live.last.Status == ClaudeShell
	w.mu.Unlock()
	if !shell {
		w.setBackgroundStale(false)
		t.bgSize = -1
		return
	}
	if conversationID != t.conversationID {
		return
	}
	info, err := os.Stat(t.path)
	now := w.now()
	if err != nil || (info.Size() == t.bgSize && (t.bgValidUntil.IsZero() || !now.After(t.bgValidUntil))) {
		return
	}
	t.bgSize = info.Size()
	tr, rerr := transcript.ReadBackgroundTasks(t.path, transcript.BackgroundTaskAgedOutCap, now)
	t.bgValidUntil = tr.ValidUntil
	reading := backgroundtask.Resolve(backgroundtask.PidShell, tr, rerr)
	if reading.Disagree && !w.disagreeLogged {
		w.disagreeLogged = true
		w.log.Warn("pid file says shell but the transcript shows no background task; clearing +bg", "session", conversationID)
	}
	w.setBackgroundStale(reading.Disagree)
}

func (w *PidWatcher) setBackgroundStale(stale bool) {
	w.mu.Lock()
	changed := w.live.bgStale != stale
	w.live.bgStale = stale
	w.mu.Unlock()
	if changed {
		w.changed()
	}
}

type pidFile struct {
	PidStatus
	SessionID string `json:"sessionId"`
	StartedAt int64  `json:"startedAt"`
	// StatusUpdatedAt is claude's stamp (Unix ms) of its last status write.
	StatusUpdatedAt int64 `json:"statusUpdatedAt"`
}

// read reports false for a file that is missing, half-written or older than
// the spawn.
func (w *PidWatcher) read(path string) (pidFile, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return pidFile{}, false
	}
	var f pidFile
	if json.Unmarshal(data, &f) != nil || f.StartedAt < w.notBefore {
		return pidFile{}, false
	}
	return f, true
}

// descendantSearchCap is the longest gap between searches for a descendant's
// pid file.
const descendantSearchCap = time.Second

// findDescendant finds the file of a claude that a wrapper started as a child
// or grandchild of the spawned pid. claude names the file after its own pid,
// so the spawned pid's file never appears. A search reads only files written
// since the spawn and runs ps only when one of them is new; it backs off so a
// session that never writes a file costs little.
func (w *PidWatcher) findDescendant() (string, pidFile, bool) {
	d := &w.descendant
	now := w.now()
	if now.Before(d.nextSearch) {
		return "", pidFile{}, false
	}
	if path, f, ok := w.searchDescendant(); ok {
		return path, f, true
	}
	d.searchGap = min(max(2*d.searchGap, pidStatusPoll), descendantSearchCap)
	d.nextSearch = now.Add(d.searchGap)
	return "", pidFile{}, false
}

func (w *PidWatcher) searchDescendant() (string, pidFile, bool) {
	entries, err := os.ReadDir(w.sessionsDir)
	if err != nil {
		return "", pidFile{}, false
	}
	type candidate struct {
		pid  int
		path string
		f    pidFile
	}
	var candidates []candidate
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".json")
		pid, err := strconv.Atoi(name)
		if !ok || err != nil || pid == w.pid || w.descendant.rejected[pid] {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().UnixMilli() < w.notBefore {
			continue
		}
		path := filepath.Join(w.sessionsDir, e.Name())
		if f, ok := w.read(path); ok {
			candidates = append(candidates, candidate{pid, path, f})
		}
	}
	if len(candidates) == 0 {
		return "", pidFile{}, false
	}
	parents, err := w.parents()
	if err != nil {
		return "", pidFile{}, false
	}
	for _, c := range candidates {
		if descends(parents, c.pid, w.pid) {
			return c.path, c.f, true
		}
		if w.descendant.rejected == nil {
			w.descendant.rejected = map[int]bool{}
		}
		w.descendant.rejected[c.pid] = true
	}
	return "", pidFile{}, false
}

// descends reports whether pid is below ancestor in parents.
func descends(parents map[int]int, pid, ancestor int) bool {
	// The cap stops a cycle a ps snapshot taken mid-fork could show.
	for range 64 {
		ppid, ok := parents[pid]
		if !ok || ppid <= 1 {
			return false
		}
		if ppid == ancestor {
			return true
		}
		pid = ppid
	}
	return false
}

// processParents reads the process table with ps, which works the same on
// macOS and Linux and needs no cgo.
func processParents() (map[int]int, error) {
	out, err := exec.Command("ps", "-A", "-o", "pid=,ppid=").Output()
	if err != nil {
		return nil, err
	}
	parents := map[int]int{}
	for line := range strings.Lines(string(out)) {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 == nil && err2 == nil {
			parents[pid] = ppid
		}
	}
	return parents, nil
}

func (w *PidWatcher) OnChange(f func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.onChange = f
}

// changed calls the OnChange func outside the lock, so it may read the
// watcher.
func (w *PidWatcher) changed() {
	w.mu.Lock()
	f := w.onChange
	w.mu.Unlock()
	if f != nil {
		f()
	}
}

// pollTranscript sets or ends the rate limit from the transcript, reporting a
// change for the caller to announce.
func (w *PidWatcher) pollTranscript(conversationID string) (changed bool) {
	t := &w.transcript
	if conversationID != t.conversationID {
		now := w.now()
		if conversationID != t.searchID {
			t.searchID, t.searchGap, t.nextSearch = conversationID, pidStatusPoll, now
		}
		if now.Before(t.nextSearch) {
			return false
		}
		paths, err := w.find(w.projectsDir, conversationID)
		if err != nil || len(paths) != 1 {
			t.nextSearch = now.Add(t.searchGap)
			t.searchGap = min(2*t.searchGap, transcriptSearchCap)
			return false
		}
		t.conversationID, t.path, t.size = conversationID, paths[0], -1
		t.bgSize = -1
	}
	info, err := os.Stat(t.path)
	if err != nil || info.Size() == t.size {
		return false
	}
	t.size = info.Size()
	e, ok, err := transcript.LastLimit(t.path)
	if err != nil {
		return false
	}
	var limit *transcript.APIError
	if ok && e.Timestamp.UnixMilli() >= w.notBefore {
		limit = &e
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	old := w.live.rateLimit
	w.live.rateLimit = limit
	if old == nil || limit == nil {
		return old != limit
	}
	return *old != *limit
}

var _ PidStatusWatcher = (*PidWatcher)(nil)

// PidState returns the last status read, nil before the file first appears,
// and the turn count.
func (w *PidWatcher) PidState() (*PidStatus, int) {
	st := w.state()
	if !st.seen {
		return nil, st.turn
	}
	return &st.last, st.turn
}

// MissedTurns counts the turns that began and ended between two polls.
func (w *PidWatcher) MissedTurns() int { return w.state().missedTurns }

func (w *PidWatcher) state() pidState {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.held != nil {
		return *w.held
	}
	return w.live
}

// Status puts claude's last OSC 7501 report over its pid file, over a rate
// limit in its transcript, over a pre-session dialog on screen. The rate limit
// still covers their Idle and Working, but not Blocked: claude ends the limited
// turn as any other, so only the transcript ends the hold. An open picker in
// the pid file beats the report. The usage limit menu is a rate limit, not a
// Blocked picker.
func (w *PidWatcher) Status() Status {
	st := w.state()
	if st.askHeld {
		return Status{State: Blocked, Blocked: BlockedQuestion}
	}
	if st.menu {
		var message string
		if st.rateLimit != nil {
			message = st.rateLimit.Message
		}
		return Status{State: RateLimited, Message: message}
	}
	s, ok := programStatus(st.program)
	// OSC can't say a background shell outlives the turn, only the pid file's
	// shell state does: claude then reports done, or keeps reporting working.
	// A stale shell leaves that working as it is.
	shell := st.seen && st.last.Status == ClaudeShell
	if !ok || st.last.DialogOpen() || (shell && (st.program.State == "done" || st.program.State == "working" && !st.bgStale)) {
		s = pidFileStatus(st)
	}
	if s.Background && st.bgStale {
		s = Status{State: Idle}
	}
	if st.rateLimit != nil && s.State != Blocked {
		return Status{State: RateLimited, Message: st.rateLimit.Message}
	}
	if s.State == Starting && w.startup != nil && w.startup() {
		return Status{State: Blocked, Blocked: BlockedDialog}
	}
	return s
}

func pidFileStatus(st pidState) Status {
	if !st.seen {
		return Status{State: Starting}
	}
	switch st.last.Status {
	case ClaudeBusy:
		return Status{State: Working}
	case ClaudeShell:
		return Status{State: Working, Background: true}
	case ClaudeIdle:
		return Status{State: Idle}
	case ClaudeWaiting:
		kind := BlockedQuestion
		switch st.last.WaitingFor {
		case claudePermissionPrompt:
			kind = BlockedPermission
		case claudeDialogOpen:
			kind = BlockedDialog
		}
		return Status{State: Blocked, Blocked: kind, Message: st.last.WaitingFor}
	}
	return Status{State: Starting}
}

func (w *PidWatcher) ConversationID() string {
	return w.state().conversationID
}

// Program keeps the last session-wide report; a per-task one doesn't say
// what the session is doing. clear, sent on exit, hands back to the pid file.
func (w *PidWatcher) Program(r ProgramReport) {
	if r.TaskID != "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	switch r.State {
	case "clear":
		w.live.program = nil
		return
	case "working":
		w.live.turn++
	}
	w.live.program = &r
	if s, ok := programStatus(&r); ok && s.State == Idle && w.readyOSCAt.IsZero() {
		w.readyOSCAt = w.now()
	}
}

// Ready is the earlier of the pid file's idle and an OSC 7501 idle or done
// report, each stamped when seen. The screen never counts.
func (w *PidWatcher) Ready() ReadySignal {
	if w.Status().State == Blocked || w.MenuOpen() {
		return ""
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ready != "" {
		return w.ready
	}
	switch {
	case !w.readyPidAt.IsZero() && (w.readyOSCAt.IsZero() || !w.readyOSCAt.Before(w.readyPidAt)):
		w.ready = ReadyPidFile
	case !w.readyOSCAt.IsZero():
		w.ready = ReadyOSC7501
	}
	return w.ready
}

// ProgramState is the last session-wide OSC 7501 state, "" before one or
// after clear.
func (w *PidWatcher) ProgramState() string {
	st := w.state()
	if st.program == nil {
		return ""
	}
	return st.program.State
}

// MenuOpen reports the usage limit menu on screen.
func (w *PidWatcher) MenuOpen() bool { return w.state().menu }

// RateLimitMessage is the message of the transcript's rate limit and its
// line's timestamp. The usage limit menu alone is limited with neither.
// limited is false when there is no limit.
func (w *PidWatcher) RateLimitMessage() (message string, at time.Time, limited bool) {
	st := w.state()
	if st.rateLimit == nil {
		return "", time.Time{}, st.menu
	}
	return st.rateLimit.Message, st.rateLimit.Timestamp, true
}

func programStatus(r *ProgramReport) (Status, bool) {
	if r == nil {
		return Status{}, false
	}
	switch r.State {
	case "working":
		return Status{State: Working}, true
	case "done":
		return Status{State: Idle}, true
	case "idle":
		return Status{State: Idle, Cancelled: true}, true
	case "blocked":
		kind := BlockedQuestion
		if r.Kind == string(BlockedPermission) {
			kind = BlockedPermission
		}
		return Status{State: Blocked, Blocked: kind, Message: r.Message}, true
	}
	return Status{}, false
}

// Hold freezes what PidState and Status report at the current status until
// Release.
func (w *PidWatcher) Hold() {
	w.mu.Lock()
	defer w.mu.Unlock()
	held := w.live
	w.held = &held
}

func (w *PidWatcher) Release() {
	w.mu.Lock()
	w.held = nil
	w.mu.Unlock()
	w.changed()
}

// WaitLive waits up to timeout for the live status to meet cond and returns
// the live turn it met it at.
func (w *PidWatcher) WaitLive(timeout time.Duration, cond func(s PidStatus, turn int) bool) (int, bool) {
	deadline := time.Now().Add(timeout)
	for {
		w.mu.Lock()
		turn, ok := w.live.turn, cond(w.live.last, w.live.turn)
		w.mu.Unlock()
		if ok {
			return turn, true
		}
		if time.Now().After(deadline) {
			return 0, false
		}
		time.Sleep(pidStatusPoll / 4)
	}
}
