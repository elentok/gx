// Package alerting tells the person that a session needs them: the session
// banner and what goes out with it, and the Questions sent by chat.
package alerting

import (
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/elentok/gx/notifykind"
	"github.com/elentok/gx/ralphloop/notify"
	"github.com/elentok/gx/server/projects"
	"github.com/elentok/gx/server/queue"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/sound"
	"github.com/elentok/gx/tickets"
)

// DefaultDelay is how long a banner waits for further triggers to merge into it.
const DefaultDelay = time.Second

// termBundleIDs maps a TUI's TERM_PROGRAM to the app a banner click activates.
var termBundleIDs = map[string]string{
	"Apple_Terminal": "com.apple.Terminal",
	"iTerm.app":      "com.googlecode.iterm2",
	"ghostty":        "com.mitchellh.ghostty",
	"WezTerm":        "com.github.wez.wezterm",
	"vscode":         "com.microsoft.VSCode",
}

// PushSender sends a Web Push; path is a route path, never a URL. It must not block.
type PushSender interface {
	SendPush(title, body, path, tag string, urgent bool)
}

// Session is what a banner reads about a session.
type Session struct {
	Dir  string
	Info wire.SessionInfo
	Chat chat.Meta
	// BlockedAt is when the current block began.
	BlockedAt time.Time
	// ActionableReason is the saved reason; Info's also covers a block.
	ActionableReason string
}

// Focus is what the open TUIs and web tabs have on screen.
type Focus interface {
	// OnScreen reports whether a focused TUI or web tab has the session on screen.
	OnScreen(session string) bool
	// WebOnScreen reports whether a visible web tab has the session on screen.
	WebOnScreen(session string) bool
	// ClickTarget is the terminal of the most recently focused TUI and whether
	// that TUI is still connected.
	ClickTarget() (termProgram string, connected bool)
}

// Deps is what a Banners reads and writes.
type Deps struct {
	Delay    time.Duration
	Log      *slog.Logger
	Projects *projects.Registry
	Chat     *chat.Chat
	AFK      *queue.AFK
	Focus    Focus
	// Alerts sends the chat, push, web toast and desktop alerts.
	Alerts *notify.ServerChat
	// WebURL is the web listener's base URL; empty when it is off.
	WebURL func() string
	// Session finds a session by its id.
	Session func(id string) (Session, bool)
	// Start runs a goroutine that ends when Stop closes.
	Start func(func())
	Stop  <-chan struct{}
	// Login reports the watched Claude login, which decides what a session's
	// login error alerts.
	Login func() LoginState
}

// Banners holds each session's pending banner and last bannered failure.
type Banners struct {
	d  Deps
	mu sync.Mutex
	// pending is the trigger each session's waiting banner merges into.
	pending map[string]*trigger
	// failing is the failure kind each failing session last raised a banner for.
	failing map[string]string
}

type trigger struct {
	sound  sound.Name
	reason string
	flags
}

// flags are what a trigger adds to a push beyond the banner's words.
type flags struct {
	// questionSent: this wait already sent its Question, which stands in for the AFK alert.
	questionSent bool
	// failed: a new failure kind raised it; question: a Design round raised it.
	failed, question bool
	// fromLoginTest: it tells of a login error whose test has ended.
	fromLoginTest bool
}

// New builds a Banners over d.
func New(d Deps) *Banners {
	return &Banners{d: d, pending: map[string]*trigger{}, failing: map[string]string{}}
}

// Trigger schedules the session's banner, or merges into the one already
// waiting: attention beats done, and a reason replaces none.
func (b *Banners) Trigger(id string, snd sound.Name, reason string) {
	b.merge(id, snd, reason, flags{})
}

// TriggerLoginAlert is the session's alert for a login error whose test has
// ended, unless the login then blocks.
func (b *Banners) TriggerLoginAlert(id string) {
	if !sendsLoginAlert(loginAlertCase{LoginState: b.d.Login(), FromTest: true}) {
		return
	}
	b.merge(id, sound.Attention, chat.LoginErrorLabel, flags{failed: true, fromLoginTest: true})
}

func (b *Banners) merge(id string, snd sound.Name, reason string, fl flags) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if p := b.pending[id]; p != nil {
		if snd == sound.Attention {
			p.sound = snd
		}
		if reason != "" {
			p.reason = reason
		}
		p.questionSent = p.questionSent || fl.questionSent
		p.failed = p.failed || fl.failed
		p.question = p.question || fl.question
		p.fromLoginTest = p.fromLoginTest || fl.fromLoginTest
		return
	}
	b.pending[id] = &trigger{sound: snd, reason: reason, flags: fl}
	// Waits as a session watch, so close drops the banner and doesn't wait out the delay.
	b.d.Start(func() {
		delay := time.NewTimer(b.d.Delay)
		defer delay.Stop()
		select {
		case <-delay.C:
			b.fire(id)
		case <-b.d.Stop:
		}
	})
}

// NoteFailure triggers a banner when the session's failure is a new kind, and
// forgets it once the failure clears so a later one banners again. Auth and
// stalled come from the transcript, not the status, so they carry their label
// as the reason; a status failure already has its banner text.
func (b *Banners) NoteFailure(id string) {
	s, ok := b.d.Session(id)
	if !ok {
		return
	}
	// Not the session's full info: every chat poll runs this, and the rest of it costs CPU.
	f := b.d.Chat.Failure(s.Chat)
	kind := ""
	if f != nil {
		kind = f.Kind
	}
	b.mu.Lock()
	prev := b.failing[id]
	if kind == "" {
		delete(b.failing, id)
	} else {
		b.failing[id] = kind
	}
	b.mu.Unlock()
	// A watched login alerts its own errors, once their test has ended.
	if kind == "" || kind == prev || kind == wire.FailureKindAuth && !sendsLoginAlert(loginAlertCase{LoginState: b.d.Login()}) {
		return
	}
	reason := ""
	if kind == wire.FailureKindAuth || kind == wire.FailureKindStalled {
		reason = f.Label
	}
	// A Done Design exiting cleanly is expected; the Design page hides it too.
	if kind == wire.FailureKindEnded && DesignDone(b.d.Projects, s.Info.Design, s.Chat.Ticket) {
		return
	}
	b.merge(id, sound.Attention, reason, flags{failed: true})
}

// DesignDone reports whether the session is a Design whose map's Progress is Done.
func DesignDone(reg *projects.Registry, design bool, ticket string) bool {
	step, ok := designStep(reg, design, ticket)
	return ok && step == wire.ProgressDone
}

// designStep is the Progress of the map behind a Design session.
func designStep(reg *projects.Registry, design bool, ticket string) (wire.ProgressStep, bool) {
	if !design || ticket == "" {
		return "", false
	}
	addr, err := tickets.ParseQueuedAddress(ticket)
	if err != nil {
		return "", false
	}
	epics, err := reg.Epics(addr.Project)
	if err != nil {
		return "", false
	}
	for _, e := range epics {
		if e.Name == addr.Epic && e.IsMap {
			return queue.MapProgress(e), true
		}
	}
	return "", false
}

// DesignQuestion is the round a Design session waits on, as the Question
// message tells it. Text is the round's first question.
type DesignQuestion struct {
	Round int
	Text  string
}

// TriggerQuestion is Trigger for a Design that starts waiting on a Grilling
// round. It decides now, once, whether the person is told by chat: the
// Question goes out when the session is not open on screen and the round's mark
// is new, and then replaces the AFK alert of this wait's banner. Closing the
// session afterwards sends nothing more.
func (b *Banners) TriggerQuestion(id string, snd sound.Name, reason string, q DesignQuestion) {
	sent := b.sendDesignQuestion(id, q)
	b.merge(id, snd, reason, flags{questionSent: sent, question: true})
}

func (b *Banners) sendDesignQuestion(id string, q DesignQuestion) bool {
	if q.Round < 1 || q.Text == "" || b.OpenOnScreen(id) {
		return false
	}
	s, ok := b.d.Session(id)
	if !ok {
		return false
	}
	step, ok := designStep(b.d.Projects, s.Info.Design, s.Chat.Ticket)
	if !ok {
		return false
	}
	// A mark that cannot be taken sends nothing: a message may be lost, never doubled.
	// The round number restarts with each conversation (a handoff starts a new one
	// under the same session id), so the conversation is part of the key.
	isNew, err := b.d.Alerts.MarkOnce(fmt.Sprintf("question:%s:%s:%d", id, s.Chat.ConversationID, q.Round))
	if err != nil {
		b.d.Log.Warn("design question mark", "session", id, "err", err)
		return false
	}
	if !isNew {
		return false
	}
	addr, err := tickets.ParseQueuedAddress(s.Chat.Ticket)
	if err != nil {
		return false
	}
	project := s.Info.Project
	b.d.Alerts.DesignQuestion(project, b.d.Projects.ChatOverride(project), addr.Epic, string(step), q.Round, q.Text, designLink(b.d.WebURL(), s))
	return true
}

// NoteQuestionCards sends one Chat question for each dialog, Codex or permission
// card a plain chat newly shows (the router gives it to Push too), unless the
// session is open on screen. Other session
// classes send none: they have their own Question or banner.
func (b *Banners) NoteQuestionCards(id string) {
	if b.OpenOnScreen(id) {
		return
	}
	s, ok := b.d.Session(id)
	if !ok || chat.ClassOf(s.Chat) != chat.ClassPlain {
		return
	}
	for _, card := range b.d.Chat.Cards(s.Dir, s.Chat, chat.Snapshot{}) {
		if card.Source != wire.CardSourceClaudeDialog && card.Source != wire.CardSourceCodex && card.Source != wire.CardSourcePermission {
			continue
		}
		// Permission and screen-read ids hold the turn, which an empty snapshot
		// leaves at zero, so the block's own start time tells two blocks of one
		// dialog apart.
		key := fmt.Sprintf("chat-question:%s:%s:%s", id, card.Source, card.ID)
		if card.Source == wire.CardSourcePermission || card.Fallback {
			key += fmt.Sprintf(":%d", s.BlockedAt.UnixNano())
		}
		// A mark that cannot be taken sends nothing: a message may be lost, never doubled.
		isNew, err := b.d.Alerts.MarkOnce(key)
		if err != nil {
			b.d.Log.Warn("chat question mark", "session", id, "err", err)
			continue
		}
		if !isNew {
			continue
		}
		info := s.Info
		b.d.Alerts.ChatQuestion(info.Project, b.d.Projects.ChatOverride(info.Project), info.Name, cardText(card), designLink(b.d.WebURL(), s))
	}
}

// OpenOnScreen reports whether the person already has the session open: a
// visible web tab always counts, a focused TUI only when AFK mode is off.
// The banner and the Design Question share it.
func (b *Banners) OpenOnScreen(id string) bool {
	return b.d.Focus.WebOnScreen(id) || (b.d.Focus.OnScreen(id) && !b.d.AFK.IsOn())
}

func (b *Banners) stopped() bool {
	select {
	case <-b.d.Stop:
		return true
	default:
		return false
	}
}

func (b *Banners) fire(id string) {
	b.mu.Lock()
	t := b.pending[id]
	delete(b.pending, id)
	b.mu.Unlock()
	afk, onScreen := b.d.AFK.IsOn(), b.d.Focus.OnScreen(id)
	if b.stopped() || b.OpenOnScreen(id) {
		return
	}
	s, ok := b.d.Session(id)
	if !ok {
		return
	}
	// Nor may the failed turn's Done banner alert a login error ahead of that.
	if f := b.d.Chat.Failure(s.Chat); f != nil && f.Kind == wire.FailureKindAuth {
		if !sendsLoginAlert(loginAlertCase{LoginState: LoginState{Applies: b.d.Login().Applies}, FromTest: t.fromLoginTest}) {
			return
		}
	}
	info := s.Info
	if quiet := info.Status.State == wire.SessionWorking || info.Status.State == wire.SessionStarting; quiet && s.ActionableReason == "" && t.reason == "" {
		return
	}
	title, body := bannerTitle(info), t.reason
	if body == "" {
		body = sessionStatusText(info)
	}
	link := designLink(b.d.WebURL(), s)
	// AFK adds chat without the focus check; the banner and sound keep theirs.
	if afk && !t.questionSent {
		chatBody := alertReason(info, t.reason)
		if link != "" {
			chatBody += "\n" + link
		}
		b.d.Alerts.SessionAlert(info.Project, b.d.Projects.ChatOverride(info.Project), info.Name, sessionStatusWord(info.Status.State), chatBody, info.Status.State != wire.SessionIdle)
	}
	kind := notifykind.SessionAlert
	if t.question {
		kind = notifykind.DesignQuestion
	}
	urgent := s.ActionableReason != "" || info.Status.State == wire.SessionBlocked || t.failed || t.question
	target := pushTarget(s)
	b.d.Alerts.Push(notify.PushNote{Kind: kind, Title: title, Body: body, Target: target, Tag: "session:" + id, Urgent: urgent, Merged: true})
	b.d.Alerts.WebToast(notify.WebToastNote{Kind: kind, Title: title, Body: body, Target: target})
	if onScreen {
		return
	}
	term, connected := b.d.Focus.ClickTarget()
	note := notify.DesktopNote{
		Kind: kind, Session: true, Title: title, Body: body, Sound: t.sound,
		Group:    "gx-agent-" + info.ID,
		Activate: termBundleIDs[term],
		Link:     link,
	}
	if connected {
		note.Execute = "gx agents focus " + info.ID
	}
	b.d.Alerts.Desktop(note)
}
