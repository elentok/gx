package sessions

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/nativerunner"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/proccap"
	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/ralphloop/agent/agenttier"
	"github.com/elentok/gx/server/health"
	"github.com/elentok/gx/server/imagestore"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/ticketgit"
)

// errSessionNameTaken is saveNewSession's refusal of a unique name that a live
// session already has.
var errSessionNameTaken = errors.New("a live session already has this name")

// sessionMetaFile holds a session's meta in its state dir.
const sessionMetaFile = "meta.json"

// holderDialTimeout bounds how long a new session's holder has to open its
// socket before the session counts as crashed.
const holderDialTimeout = 10 * time.Second

// sessionStopTimeout bounds how long a stop waits for the holder to save its
// exit; it outlasts the holder's own SIGTERM-to-SIGKILL grace.
const sessionStopTimeout = 15 * time.Second

// sessionStatusOf maps a Watch's status to a Session status.
func SessionStatusOf(st harness.Status) wire.SessionStatus {
	out := wire.SessionStatus{Kind: string(st.Blocked), Message: st.Message, Background: st.Background}
	switch st.State {
	case harness.Working:
		out.State = wire.SessionWorking
	case harness.Idle:
		out.State = wire.SessionIdle
	case harness.Blocked:
		out.State = wire.SessionBlocked
	case harness.RateLimited:
		out.State = wire.SessionRateLimited
	default:
		out.State = wire.SessionStarting
	}
	return out
}

func Refusal(reason, msg string) wire.SessionResult {
	return wire.SessionResult{Refused: true, Reason: reason, Message: msg}
}

func (mg *Manager) SessionCreateWrite(w http.ResponseWriter, r *http.Request) {
	var req wire.CreateSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	res, err := mg.CreateSession(req, SessionCtx{})
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	wire.WriteJSON(w, res)
}

// CreateSession makes the session's state dir, writes its meta and starts its
// holder. It writes no ticket status and takes no slot or permit.
func (mg *Manager) CreateSession(req wire.CreateSessionRequest, sc SessionCtx) (wire.SessionResult, error) {
	if req.Project == "" || (req.Dir == "") == (req.Worktree == "") {
		return Refusal(wire.ReasonSessionBadRequest, "a session needs a project and either a dir or a new worktree"), nil
	}
	if req.Worktree == "" {
		if fi, err := os.Stat(req.Dir); err != nil || !fi.IsDir() {
			return Refusal(wire.ReasonSessionBadRequest, fmt.Sprintf("dir %s does not exist", req.Dir)), nil
		}
	}
	if req.Tier != "" && !req.Tier.Valid() {
		return Refusal(wire.ReasonSessionBadRequest, fmt.Sprintf("unknown tier %q (want light, worker or strongest)", req.Tier)), nil
	}
	from := "the request"
	if req.Harness == "" {
		req.Harness = mg.projects.LaunchHarness(req.Project)
		from = mg.harness.DefaultHarnessSource(req.Project)
	}
	if _, err := harness.Lookup(agentrunner.Kind(req.Harness)); err != nil {
		return Refusal(wire.ReasonSessionUnknownHarness, err.Error()), nil
	}
	if res, refused := mg.ClaudeStartRefusal(req.Harness); refused {
		return res, nil
	}
	if msg := mg.harness.InteractiveMissingReason(req.Harness, req.Project, from); msg != "" {
		return Refusal(wire.ReasonSessionHarnessMissing, msg), nil
	}
	conv, err := nativerunner.NewUUID()
	if err != nil {
		return wire.SessionResult{}, err
	}
	tier := cmp.Or(req.Tier, agent.TierWorker)
	if sc.LaunchDesign {
		tier = mg.Maps.DesignLaunchTier(req.Ticket)
	}
	meta := Meta{
		Harness:        req.Harness,
		Project:        req.Project,
		Dir:            req.Dir,
		MadeWorktree:   req.Worktree != "" || req.MadeWorktree,
		Name:           req.Name,
		Ticket:         req.Ticket,
		FixOf:          req.FixOf,
		Initiative:     sc.Initiative,
		InitiativeStep: sc.InitiativeStep, InitiativeMilestone: sc.InitiativeMilestone,
		LaunchDesign:   sc.LaunchDesign,
		FirstPrompt:    req.Prompt,
		RemoteControl:  sc.RemoteControl,
		RebaseNote:     req.RebaseNote,
		AutoSends:      sc.AutoSends,
		ConversationID: conv,
		CreatedAt:      time.Now(),
	}
	if sc.design || (req.Ticket != "" && mg.Maps.OnMapEpic(req.Ticket)) {
		meta.Flow = tickets.FlowDesign
	}
	if sc.Flow != "" {
		meta.Flow, meta.FlowKey = sc.Flow, sc.FlowKey
	}
	// Saved with the chat, so that no show can miss it.
	if sc.Presentation != "" {
		meta.RecordPresentation(sc.Presentation, meta.CreatedAt)
	}
	meta.CodexAppServer = sc.webChat && isPlainCodex(&meta) && mg.settings.Load().CodexAppServerPilot
	mg.Launcher.applyTier(&meta, tier)
	applyChosenModel(&meta, sc.Model, sc.Effort)
	if res := mg.Launcher.codexV1Refusal(meta); res.Refused {
		return res, nil
	}
	// After every refusal, so that none leaves a worktree behind.
	if req.Worktree != "" {
		dir, refusal := mg.AddSessionWorktree(req.Project, req.Worktree)
		if refusal != "" {
			return Refusal(wire.ReasonSessionBadRequest, refusal), nil
		}
		meta.Dir = dir
		meta.Name = cmp.Or(meta.Name, req.Worktree)
	}
	// After every refusal, so that none leaves an orphan claim.
	if sc.PickDesignTicket {
		meta.DesignTicket = sc.PrevDesignTicket
		if prompt, ok := mg.designTicketPrompt(&meta, meta.Ticket); ok {
			meta.FirstPrompt = prompt
		}
	}
	dir, err := mg.saveNewSession(&meta, req.UniqueName)
	if errors.Is(err, errSessionNameTaken) {
		return Refusal(wire.ReasonSessionNameTaken, fmt.Sprintf("a live session is already named %q", meta.Name)), nil
	}
	if err != nil {
		return wire.SessionResult{}, err
	}
	if err := mg.saveFirstAttachments(dir, &meta, sc.ImagePaths, sc.FilePaths); err != nil {
		mg.endFailedStart(dir, &meta)
		return wire.SessionResult{}, err
	}
	if meta.IsDesign() && meta.Ticket != "" {
		// Cosmetic: a failed stamp must not fail the session.
		if err := mg.Maps.StampDesignStart(meta.Ticket, meta.CreatedAt); err != nil {
			mg.log.Warn("stamp design start", "session", meta.ID, "ticket", meta.Ticket, "err", err)
		}
	}
	id := meta.ID
	mg.Conv.Record(meta.ConvSession())
	mg.Watches.MetaMu.Lock()
	err = mg.Launcher.startSessionHolder(dir, &meta, req.Cols, req.Rows, false)
	if err != nil {
		mg.endFailedStart(dir, &meta)
	}
	mg.Watches.MetaMu.Unlock()
	if err != nil {
		return wire.SessionResult{}, err
	}
	mg.Watches.Start(func() { mg.watchSession(dir, id, 0, time.Time{}, false) })
	mg.events.Publish(wire.EventSessionChanged, id)
	info := meta.Info()
	return wire.SessionResult{Session: &info}, nil
}

// Launcher is the launch side of the Manager's sessions: the model a launch
// runs, the refusals before it, and the holder start.
type Launcher struct{ mg *Manager }

// applyTier sets the session's tier and the model and effort it resolves to.
func (l *Launcher) applyTier(meta *Meta, tier agent.Tier) {
	meta.Tier = tier
	meta.Model, meta.Effort = agenttier.ResolveTier(l.mg.projects.AgentsConfig(meta.Project), agent.AgentFor(meta.Harness), tier)
}

// applyChosenModel replaces the tier's model and effort with the person's pick
// and marks it hand-chosen, so launch args keep it over a configured flag.
func applyChosenModel(meta *Meta, model, effort string) {
	if model == "" {
		return
	}
	meta.Model, meta.Effort, meta.SwitchedByHand = model, effort, true
}

// AddSessionWorktree makes worktree name from the project's trunk, as the
// Worktrees tab does: at <linked worktree dir>/<name> on branch <name>. It
// returns the new worktree's path, or why it could not be made.
func (mg *Manager) AddSessionWorktree(project, name string) (string, string) {
	if !filepath.IsLocal(name) {
		return "", fmt.Sprintf("bad worktree name %q", name)
	}
	projectDir, repoDir, err := mg.projects.Of(project)
	if err != nil {
		return "", err.Error()
	}
	repo, err := git.FindRepo(repoDir)
	if err != nil {
		return "", err.Error()
	}
	trunk, err := ticketgit.Trunk(projectDir, repo.Root)
	if err != nil {
		return "", err.Error()
	}
	path := filepath.Join(repo.LinkedWorktreeDir(), name)
	if err := git.AddWorktree(*repo, name, path, trunk); err != nil {
		return "", fmt.Sprintf("create worktree %s: %v", name, err)
	}
	return path, ""
}

// saveNewSession gives meta its id and, when it has no name, the lowest free
// `<project>-<n>`, then saves it. Holding metaMu keeps two creates from
// taking the same name. With unique, a live session that already has the name
// refuses the save with errSessionNameTaken; an Exited one does not. A given
// automatic name (AutoName) that any session has is replaced by a free one.
func (mg *Manager) saveNewSession(meta *Meta, unique bool) (string, error) {
	mg.Watches.MetaMu.Lock()
	defer mg.Watches.MetaMu.Unlock()
	if meta.Name == "" || meta.AutoName || unique {
		list, err := mg.ListSessions()
		if err != nil {
			return "", err
		}
		if meta.AutoName && slices.ContainsFunc(list, func(si wire.SessionInfo) bool { return si.Name == meta.Name }) {
			meta.Name = ""
		}
		if meta.Name == "" {
			meta.Name, meta.AutoName = freeSessionName(meta.Project, list), true
		} else if unique && slices.ContainsFunc(list, func(si wire.SessionInfo) bool {
			return si.Name == meta.Name && si.Status.State != wire.SessionExited
		}) {
			return "", errSessionNameTaken
		}
	}
	id, dir, err := makeSessionDir(mg.cfg.SessionsDir)
	if err != nil {
		return "", err
	}
	meta.ID = id
	return dir, WriteMeta(dir, *meta)
}

func freeSessionName(project string, list []wire.SessionInfo) string {
	taken := map[string]bool{}
	for _, s := range list {
		taken[s.Name] = true
	}
	for n := 1; ; n++ {
		if name := fmt.Sprintf("%s-%d", project, n); !taken[name] {
			return name
		}
	}
}

// makeSessionDir claims a fresh short id by creating its dir. The id stays
// short because holder.sock lives in the dir and unix socket paths are
// length-limited.
func makeSessionDir(root string) (id, dir string, err error) {
	if err := os.MkdirAll(root, 0o700); err != nil {
		return "", "", err
	}
	for range 8 {
		var b [3]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", "", err
		}
		id = hex.EncodeToString(b[:])
		dir = filepath.Join(root, id)
		err = os.Mkdir(dir, 0o700)
		if !errors.Is(err, fs.ErrExist) {
			return id, dir, err
		}
	}
	return "", "", errors.New("no free session id")
}

// startSessionHolder runs the harness's Launch, or its Resume of the saved
// conversation, in a detached holder, at cols x rows, else the session's last
// saved size, else the loop default, and saves meta with the size it used.
// The caller holds metaMu.
func (l *Launcher) startSessionHolder(dir string, meta *Meta, cols, rows int, resume bool) error {
	return l.startSessionHolderAs(dir, meta, nil, cols, rows, resume)
}

// launchOverride is what a switch launches with in place of the saved record,
// so the new agent runs the new model while the record keeps the old one until
// that agent is idle. SwitchedAt is the switch's own launch time, not the
// previous record's.
type launchOverride struct {
	Model, Effort string
	ByHand        bool
	SwitchedAt    time.Time
}

// startSessionHolderAs is startSessionHolder with the launch taken from
// override (nil for none) rather than from the meta it saves.
func (l *Launcher) startSessionHolderAs(dir string, meta *Meta, override *launchOverride, cols, rows int, resume bool) error {
	mg := l.mg
	launchMeta := *meta
	if override != nil {
		launchMeta.Model, launchMeta.Effort = override.Model, override.Effort
		launchMeta.SwitchedByHand, launchMeta.SwitchedAt = override.ByHand, override.SwitchedAt
	}
	if cols <= 0 || rows <= 0 {
		cols, rows = meta.Cols, meta.Rows
	}
	if cols <= 0 || rows <= 0 {
		cols, rows = holder.HolderCols, holder.HolderRows
	}
	meta.Cols, meta.Rows = cols, rows
	meta.CodexTurnID = ""
	meta.CodexAppServer = meta.CodexAppServer && !resume // Remote resume requires hook review.
	prefill := !resume && override == nil && mg.canPrefill(meta)
	claudeArgs := mg.settings.Load().AgentsClaudeArgs // read once: record and launch agree
	meta.FirstPrefilled, meta.AddDirs = prefill, harness.AddDirValues(agentrunner.Kind(meta.Harness), claudeArgs)
	if err := WriteMeta(dir, *meta); err != nil {
		return err
	}
	if meta.IsDesign() && meta.Ticket != "" {
		mg.Maps.DesignStarted(meta.Ticket)
	}
	h, err := harness.Lookup(agentrunner.Kind(meta.Harness))
	if err != nil {
		return err
	}
	vars, agentsCfg := mg.projects.LaunchVariablesLogged(meta.Project), mg.projects.AgentsConfig(meta.Project) // vars win over the server env, lose to what gx sets below
	env := slices.Concat(mg.cfg.Env, vars)
	if meta.Harness == string(harness.Codex) {
		// The SessionStart hook writes Codex's own session id here; without it
		// the meta keeps gx's UUID and the chat misses the rollout.
		env = append(env, harness.CodexSessionEnv(dir)...)
		if !launchMeta.SwitchedAt.IsZero() {
			env = append(env, harness.CodexSwitchedAtEnv+"="+launchMeta.SwitchedAt.Format(time.RFC3339Nano))
		}
	}
	opts := harness.LaunchOptions{
		SessionID: meta.ConversationID,
		Args:      launchArgs(&launchMeta, claudeArgs, l.codexRoots(meta, vars...), harness.GXChatPromptFile(), agentsCfg.CodexPassEnvOn()),
		Env:       env,
		Cwd:       meta.Dir,
		// Only loop agents get the `gx tickets ask` text.
		Prompt: harness.GXChatPrompt,
	}
	home := harness.LookupEnv(env, "HOME")
	granted := agentsCfg.WritableDirectories
	// Claude reads a sent file by its path. Codex needs no grant to read, and
	// one there would be a writable root.
	if meta.Harness == string(harness.Claude) {
		files := filepath.Join(dir, imagestore.FilesDir)
		if err := os.MkdirAll(files, 0o700); err != nil {
			return err
		}
		granted = slices.Concat(granted, []string{files})
	}
	opts.Args = harness.WritableDirectoryArgs(agentrunner.Kind(meta.Harness), opts.Args, granted, home, harness.CodexHomeIn(env), meta.Dir)
	launch := h.Launch(opts)
	if resume {
		var ok bool
		if launch, ok = h.Resume(meta.ConversationID, opts); !ok {
			return fmt.Errorf("harness %s cannot resume", meta.Harness)
		}
	}
	if prefill {
		launch.Args = append(launch.Args, "--prefill", meta.FirstPrompt)
	}
	holder := mg.cfg.Holder
	if len(holder) == 0 {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		holder = []string{exe, "agent-holder"}
	}
	args := slices.Concat(holder[1:],
		[]string{
			"--session-id", meta.ConversationID,
			"--harness", meta.Harness,
			"--gx-session", meta.ID,
			"--cols", strconv.Itoa(cols), "--rows", strconv.Itoa(rows),
			"--dir", dir,
		},
		l.procCapArgs(),
		trustFlag(meta.MadeWorktree || projects.InScratchWorkspace(mg.cfg.TicketStore, meta.Dir)),
		holdInputFlag(meta.FirstPrompt != ""))
	if meta.CodexAppServer {
		args = append(args, "--codex-app-server")
	}
	args = append(args, "--", launch.Name)
	args = append(args, launch.Args...)
	cmd := exec.Command(holder[0], args...)
	cmd.Dir = meta.Dir
	cmd.Env = launch.Env
	if err := nativerunner.StartDetached(cmd); err != nil {
		return fmt.Errorf("start session holder: %w", err)
	}
	// Reap the holder; it outlives the server otherwise.
	go func() { _ = cmd.Wait() }()
	return nil
}

// procCapArgs is the holder's cap flag for a launch now, from the live
// headroom setting.
func (l *Launcher) procCapArgs() []string {
	mg := l.mg
	src := proccap.Source{
		Headroom: func() int { return mg.settings.Load().Watchdog.UlimitHeadroom },
		Count:    mg.cfg.ProcCount,
	}
	return proccap.Args(src.Limit(mg.log))
}

// launchArgs is the extra harness args of a launch or resume. Only Claude and
// Codex get any. The model, effort and remote-control name come from the meta,
// never the settings, so a resume keeps what the launch used.
func launchArgs(meta *Meta, claudeArgs, codexRoots []string, chatPromptFile string, codexPassEnv bool) []string {
	switch meta.Harness {
	case string(harness.Codex):
		return harness.CodexArgs(harness.CodexArgsInput{Model: meta.Model, Effort: meta.Effort, WritableRoots: codexRoots, QuestionTool: isPlainCodex(meta), PassEnv: codexPassEnv})
	case string(harness.Claude):
		return claudeLaunchArgs(meta, claudeArgs, chatPromptFile)
	default:
		return nil
	}
}

// claudeLaunchArgs is launchArgs for Claude. The chat prompt goes through
// chatPromptFile, on launch and resume alike; Codex gets it as a launch
// option instead.
func claudeLaunchArgs(meta *Meta, claudeArgs []string, chatPromptFile string) []string {
	args := slices.Clone(claudeArgs)
	if meta.IsStepped() {
		args = agentrunner.WithDesignDisallowedTools(args)
	}
	// A configured flag wins over the tier for its knob, but not over a hand
	// switch: that one drops the configured flag so exactly one remains.
	for _, knob := range [][2]string{{"--model", meta.Model}, {"--effort", meta.Effort}} {
		flag, value := knob[0], knob[1]
		if value == "" {
			continue
		}
		if meta.SwitchedByHand {
			args = withoutFlag(args, flag)
		} else if hasFlag(claudeArgs, flag) {
			continue
		}
		args = append(args, flag, value)
	}
	if meta.RemoteControl != "" {
		args = append(args, "--remote-control", meta.RemoteControl)
	}
	if meta.IsDesign() {
		args = append(args, harness.ClaudeGuardBashHookArgs()...)
	}
	if isPlainClaude(meta) || isFixClaude(meta) {
		// The other launches ban the tool or never ask a person.
		args = append(args, harness.ClaudeAskHookArgs()...)
	}
	return harness.WithGXChatPrompt(append(args, harness.ClaudeSessionStartHookArgs()...), chatPromptFile)
}

// isPlainClaude is a Claude chat with no flow, ticket or fix-of.
func isPlainClaude(meta *Meta) bool {
	return meta.Harness == string(harness.Claude) && meta.Flow == "" && meta.Ticket == "" && meta.FixOf == ""
}

// isFixClaude is a Claude Fix agent: it may ask a person, so it gets the ask hook.
func isFixClaude(meta *Meta) bool {
	return meta.Harness == string(harness.Claude) && meta.FixOf != ""
}

// isPlainCodex is a Codex chat with no flow, ticket or fix-of.
func isPlainCodex(meta *Meta) bool {
	return meta.Harness == string(harness.Codex) && meta.Flow == "" && meta.Ticket == "" && meta.FixOf == ""
}

// codexRoots are the writable roots of a Codex session: its dir's git dirs,
// the project's ticket-store dir, which holds every epic dir, and the roots
// every Codex launch gets (see projects.Registry.CodexRoots). Other harnesses
// get none.
func (l *Launcher) codexRoots(meta *Meta, env ...string) []string {
	if meta.Harness != string(harness.Codex) {
		return nil
	}
	mg := l.mg
	var extra []string
	if d, err := mg.projects.Dir(meta.Project); err == nil {
		extra = append(extra, d)
	}
	extra = append(extra, mg.projects.CodexRoots(meta.Project, env...)...)
	return harness.CodexWritableRoots(meta.Dir, extra...)
}

// hasFlag reports whether args hold flag, bare or as flag=value.
func hasFlag(args []string, flag string) bool {
	return slices.ContainsFunc(args, func(a string) bool {
		return a == flag || strings.HasPrefix(a, flag+"=")
	})
}

// withoutFlag returns args without flag, in both the "flag value" and the
// "flag=value" form. It never changes args.
func withoutFlag(args []string, flag string) []string {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == flag:
			i++ // the value goes too
		case strings.HasPrefix(args[i], flag+"="):
		default:
			out = append(out, args[i])
		}
	}
	return out
}

// endFailedStart saves a session whose holder did not start as Exited
// crashed. Left Starting, it has no holder and no watch: Remove and Resume
// refuse it and a server start with agents.restore-sessions-on-start on would
// auto-resume a conversation that never ran. The caller holds metaMu.
func (mg *Manager) endFailedStart(dir string, meta *Meta) {
	mg.recordSessionExit(meta, wire.SessionExitCrashed)
	if err := WriteMeta(dir, *meta); err != nil {
		mg.log.Warn("save session meta", "session", meta.ID, "err", err)
		return
	}
	mg.events.Publish(wire.EventSessionChanged, meta.ID)
}

// trustFlag has the holder answer the trust dialog, only for a dir gx made (a
// worktree, or the scratch workspace): any other is left for the person to
// trust.
func trustFlag(gxMadeDir bool) []string {
	if gxMadeDir {
		return []string{"--trust"}
	}
	return nil
}

// holdInputFlag has gx own the input from launch until the first prompt's
// keys are sent; a session without a first prompt keeps the old behaviour.
func holdInputFlag(hasFirstPrompt bool) []string {
	if hasFirstPrompt {
		return []string{"--hold-input"}
	}
	return nil
}

func WriteMeta(dir string, meta Meta) error {
	data, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFilePrivateAtomic(filepath.Join(dir, sessionMetaFile), data)
}

// ListSessions reads every session dir, oldest first. A dir without a
// readable meta is skipped: it is a create still in flight or a torn one.
func (mg *Manager) ListSessions() ([]wire.SessionInfo, error) {
	metas, err := mg.ListSessionMetas()
	if err != nil {
		return nil, err
	}
	out := make([]wire.SessionInfo, len(metas))
	for i, m := range metas {
		out[i] = mg.SessionInfo(m)
	}
	return out, nil
}

// DesignSessions is ListSessions narrowed to the Design sessions of the map at
// address, so no info is built for the others.
func (mg *Manager) DesignSessions(address string) ([]wire.SessionInfo, error) {
	metas, err := mg.ListSessionMetas()
	if err != nil {
		return nil, err
	}
	var out []wire.SessionInfo
	for _, m := range metas {
		if m.IsDesign() && oneoff.EpicAddress(m.Ticket) == address {
			out = append(out, mg.SessionInfo(m))
		}
	}
	return out, nil
}

// MetaFile is the file that holds the session's details.
func (mg *Manager) MetaFile(id string) string {
	return filepath.Join(mg.cfg.SessionsDir, id, sessionMetaFile)
}

// ListSessionMetas is listSessions before the info is built.
func (mg *Manager) ListSessionMetas() ([]Meta, error) {
	entries, err := os.ReadDir(mg.cfg.SessionsDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var metas []Meta
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		meta, err := ReadMeta(filepath.Join(mg.cfg.SessionsDir, e.Name()))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			mg.log.Warn("unreadable session meta", "session", e.Name(), "err", err)
			continue
		}
		metas = append(metas, meta)
	}
	slices.SortFunc(metas, func(a, b Meta) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return metas, nil
}

func ReadMeta(dir string) (Meta, error) {
	var meta Meta
	data, err := os.ReadFile(filepath.Join(dir, sessionMetaFile))
	if err != nil {
		return meta, err
	}
	return meta, json.Unmarshal(data, &meta)
}

// SessionMetas gives the health owner probe its session reads. It caches them,
// since the storm watchdog reads every session dir on each poll.
type SessionMetas struct {
	cache *tickets.StatCache[metaRead]
}

type metaRead struct {
	meta health.SessionMeta
	err  error
}

func NewSessionMetas() *SessionMetas {
	return &SessionMetas{cache: tickets.NewStatCache(func(r metaRead) metaRead { return r })}
}

func (s *SessionMetas) Meta(dir string) (health.SessionMeta, error) {
	r := s.cache.Get(filepath.Join(dir, sessionMetaFile), func() metaRead {
		meta, err := ReadMeta(dir)
		return metaRead{err: err, meta: health.SessionMeta{
			Run: meta.Run, Name: meta.Name, Ticket: meta.Ticket,
			Exited: meta.Status.State == wire.SessionExited,
		}}
	})
	return r.meta, r.err
}

// SessionDir resolves a request's session to its state dir and meta, or the
// refusal for an id that names none.
func (mg *Manager) SessionDir(id string) (string, Meta, wire.SessionResult, error) {
	if id == "" || filepath.Base(id) != id || strings.HasPrefix(id, ".") {
		return "", Meta{}, Refusal(wire.ReasonSessionBadRequest, fmt.Sprintf("bad session id %q", id)), nil
	}
	dir := filepath.Join(mg.cfg.SessionsDir, id)
	meta, err := ReadMeta(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return "", Meta{}, Refusal(wire.ReasonSessionUnknown, fmt.Sprintf("session %s not found; it may have ended or been removed", id)), nil
	}
	return dir, meta, wire.SessionResult{}, err
}

// Stopper stops the Manager's sessions.
type Stopper struct{ mg *Manager }

// StopSession marks the session stopped by the person, then has its holder
// end claude and waits for the holder to save its exit and last screen. It
// leaves no Unread.
func (s *Stopper) StopSession(req wire.SessionRequest) (wire.SessionResult, error) {
	return s.stop(req, false)
}

// StopSessionNoResume is StopSession for a stop that no new session may undo.
func (s *Stopper) StopSessionNoResume(req wire.SessionRequest) (wire.SessionResult, error) {
	return s.stop(req, true)
}

func (s *Stopper) stop(req wire.SessionRequest, noResume bool) (wire.SessionResult, error) {
	mg := s.mg
	dir, starting, res, err := s.markSessionStopped(req.ID, noResume)
	if res.Refused || err != nil {
		return res, err
	}
	// A Starting session's holder may not have opened its socket yet; left
	// undialed, it would run on with no session to stop it.
	dial := holder.DialHolder
	if starting {
		dial = mg.dialNewHolder
	}
	// A holder that is already gone has nothing to stop; its exit is recorded
	// below all the same.
	if c, err := dial(dir); err == nil {
		if err := c.Stop(); err != nil {
			return wire.SessionResult{}, fmt.Errorf("stop session %s: %w", req.ID, err)
		}
		waitForFile(filepath.Join(dir, holder.ExitCodeFile), sessionStopTimeout)
	}
	if err := mg.UpdateSessionMeta(dir, req.ID, func(m *Meta) bool { return mg.recordSessionExit(m, wire.SessionExitClean) }); err != nil {
		return wire.SessionResult{}, err
	}
	meta, err := ReadMeta(dir)
	if err != nil {
		return wire.SessionResult{}, err
	}
	info := meta.Info()
	return wire.SessionResult{Session: &info}, nil
}

// markSessionStopped saves Stopped before the holder is asked to stop, so the
// watch records the exit the stop causes as clean. starting reports the
// session was still Starting.
func (s *Stopper) markSessionStopped(id string, noResume bool) (dir string, starting bool, res wire.SessionResult, err error) {
	mg := s.mg
	mg.Watches.MetaMu.Lock()
	defer mg.Watches.MetaMu.Unlock()
	dir, meta, res, err := mg.SessionDir(id)
	if res.Refused || err != nil {
		return "", false, res, err
	}
	if meta.Status.State == wire.SessionExited {
		return "", false, Refusal(wire.ReasonSessionNotLive, fmt.Sprintf("session %s has exited", id)), nil
	}
	meta.Stopped, meta.NoResume = true, noResume
	starting = meta.Status.State == "" || meta.Status.State == wire.SessionStarting
	return dir, starting, wire.SessionResult{}, WriteMeta(dir, meta)
}

func waitForFile(path string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// RemoveSession deletes an Exited session's state dir, never its Dir. A live
// session is refused needs-yes; RemoveTarget stops it first when yes came.
func (mg *Manager) RemoveSession(req wire.SessionRequest) (wire.SessionResult, error) {
	mg.Watches.MetaMu.Lock()
	defer mg.Watches.MetaMu.Unlock()
	dir, meta, res, err := mg.SessionDir(req.ID)
	if res.Refused || err != nil {
		return res, err
	}
	if meta.Status.State != wire.SessionExited {
		return Refusal(wire.ReasonNeedsYes, fmt.Sprintf("session %s is live; removing it stops it, so confirm", req.ID)), nil
	}
	// Again at Remove: the chat may have been renamed since it exited.
	mg.recordClose(meta)
	if err := os.RemoveAll(dir); err != nil {
		return wire.SessionResult{}, err
	}
	mg.events.Publish(wire.EventSessionChanged, req.ID)
	mg.diffDirs.Forget(meta.Dir)
	mg.sessionGone(req.ID)
	if mg.OnSessionRemoved != nil {
		mg.OnSessionRemoved(req.ID)
	}
	info := meta.Info()
	return wire.SessionResult{Session: &info}, nil
}

// RemoveExitedSessions removes every Exited session through RemoveSession, so a
// sweep and a single remove share their semantics. A session that goes live or
// vanishes between the listing and its removal is skipped.
func (mg *Manager) RemoveExitedSessions(req wire.RemoveExitedRequest) (wire.RemoveExitedResult, error) {
	metas, err := mg.ListSessionMetas()
	if err != nil {
		return wire.RemoveExitedResult{}, err
	}
	out := wire.RemoveExitedResult{Removed: []string{}, DryRun: req.DryRun}
	for _, m := range metas {
		if m.Status.State != wire.SessionExited {
			continue
		}
		if !req.DryRun {
			res, err := mg.RemoveSession(wire.SessionRequest{ID: m.ID})
			if err != nil {
				return out, err
			}
			if res.Refused {
				continue
			}
		}
		out.Removed = append(out.Removed, m.ID)
	}
	return out, nil
}

func (mg *Manager) sessionGone(id string) {
	if mg.OnSessionGone != nil {
		mg.OnSessionGone(id)
	}
}

// UpdateSessionMeta applies change to the session's saved meta and, when it
// reports a change, saves it and publishes it.
// A Design session this change moved to Exited triggers the design cleanup, then
// DesignEnded, once the lock is released.
func (mg *Manager) UpdateSessionMeta(dir, id string, change func(*Meta) bool) error {
	meta, exited, err := mg.saveSessionMetaUpdate(dir, id, change)
	if exited {
		mg.sessionGone(id)
	}
	if exited && meta.IsDesign() {
		if project, epic, ok := strings.Cut(oneoff.EpicAddress(meta.Ticket), ":"); ok {
			time.Sleep(mg.cfg.SessionExitCleanupDelay)
			mg.designs.CleanupDesign(project, epic)
			mg.designs.DesignEnded(meta)
		}
	}
	return err
}

func (mg *Manager) saveSessionMetaUpdate(dir, id string, change func(*Meta) bool) (meta Meta, exited bool, err error) {
	mg.Watches.MetaMu.Lock()
	defer mg.Watches.MetaMu.Unlock()
	meta, err = ReadMeta(dir)
	if err != nil {
		return meta, false, fmt.Errorf("read session %s meta: %w", id, err)
	}
	wasExited := meta.Status.State == wire.SessionExited
	if !change(&meta) {
		return meta, false, nil
	}
	if err := WriteMeta(dir, meta); err != nil {
		return meta, false, fmt.Errorf("save session %s meta: %w", id, err)
	}
	mg.events.Publish(wire.EventSessionChanged, id)
	return meta, !wasExited && meta.Status.State == wire.SessionExited, nil
}

// UpdateSessionMetaOrWarn is updateSessionMeta for background callers, which
// have no request to fail.
func (mg *Manager) UpdateSessionMetaOrWarn(dir, id string, change func(*Meta) bool) {
	if err := mg.UpdateSessionMeta(dir, id, change); err != nil {
		mg.log.Warn("update session meta", "session", id, "err", err)
	}
}

// saveFirstAttachments copies the images and files into the session's folders
// and records their ids on the meta, for the first prompt.
func (mg *Manager) saveFirstAttachments(dir string, meta *Meta, images, files []string) error {
	if len(images) == 0 && len(files) == 0 {
		return nil
	}
	for _, p := range images {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		res, err := imagestore.Save(filepath.Join(dir, chat.ImagesDir), data)
		if err != nil {
			return err
		}
		if res.Refused {
			return fmt.Errorf("first prompt image %s: %s", filepath.Base(p), res.Message)
		}
		meta.FirstImages = append(meta.FirstImages, res.ID)
	}
	for _, p := range files {
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		res, err := imagestore.SaveFile(filepath.Join(dir, imagestore.FilesDir), filepath.Base(p), data)
		if err != nil {
			return err
		}
		if res.Refused {
			return fmt.Errorf("first prompt file %s: %s", filepath.Base(p), res.Message)
		}
		meta.FirstFiles = append(meta.FirstFiles, res.ID)
	}
	return WriteMeta(dir, *meta)
}

// claudeSupportsPrefill is harness.ClaudeSupportsPrefill; tests replace it.
var claudeSupportsPrefill = harness.ClaudeSupportsPrefill

// canPrefill reports whether a launch should hand the first prompt to claude
// as --prefill: plain text, no attachments, a claude that knows the flag.
// Anything else is typed once the session is ready, as before.
func (mg *Manager) canPrefill(meta *Meta) bool {
	p := meta.FirstPrompt
	return meta.Harness == string(harness.Claude) &&
		p != "" && !strings.HasPrefix(p, "/") && len(p) <= harness.PrefillMaxBytes &&
		len(meta.FirstAttachments()) == 0 &&
		claudeSupportsPrefill(mg.projects.LaunchEnv(meta.Project))
}
