// Package chat holds the parts of the session chat that need no Server: the
// transcript reads, the parsed-chat cache and the run-end parser.
package chat

import (
	"log/slog"
	"path/filepath"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/claudeauth"
	"github.com/elentok/gx/codexsession"
	"github.com/elentok/gx/server/sessions/chat/filecache"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/chatlink"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/transcript"
)

// DefaultPollInterval is how often a Poll checks its transcript when Config
// leaves ChatPollInterval zero.
const DefaultPollInterval = 2 * time.Second

// DefaultStallThreshold is how long a Working session's transcript may stay
// untouched before the session counts as stalled.
const DefaultStallThreshold = 15 * time.Minute

// RestoreCrashWindow is how soon after a Restore a crash counts as the
// Restore failing. The auto-resume window, resumeCrashWindow, is another rule.
const RestoreCrashWindow = time.Minute

// Meta is what the chat reads of a session's saved meta.
type Meta struct {
	ID, Harness, Project, Dir, Ticket, ConversationID string
	FixOf                                             string
	// RunTicket is the ticket a Queue agent works on. It is not Ticket: that
	// would make the chat read the agent as a design step.
	RunTicket string
	// PlainChat says the session is a Chat session, the only kind with links.
	PlainChat      bool
	Flow           FlowRef
	Model, Effort  string
	Status         wire.SessionStatus
	Exit           string
	RestoreCrashed bool
	// RunStartedAt is when the current run began, as on wire.SessionInfo.
	RunStartedAt time.Time
	// AddDirs is the --add-dir values the running Claude got.
	AddDirs []string
	// LinkStars are the starred links, newest star first.
	LinkStars []chatlink.Link
	// RestoredAfterRemove is as on sessmeta.Meta.
	RestoredAfterRemove bool
}

// Source is what the chat needs from the sessions that own the metas.
type Source interface {
	// SessionDir resolves a sessions-dir session; a Queue agent id is unknown.
	SessionDir(id string) (string, Meta, wire.SessionResult, error)
	// ReadableSession is SessionDir, else a live Queue agent for the reads.
	ReadableSession(id string) (string, Meta, wire.SessionResult, error)
	ReadMeta(dir string) (Meta, error)
	// CheckProjectDir returns a refusal when project or dir is not valid for a
	// new session; nil means ok.
	CheckProjectDir(project, dir string) (*wire.SessionResult, error)
	// StepFinal says whether the flow is at a step with no Continue.
	StepFinal(ref FlowRef) bool
	// NoteFailure raises the banner of a session whose failure is new.
	NoteFailure(id string)
	// NoteCards tells a plain chat's new question cards to the person.
	NoteCards(id string)
	// Stopped is closed when the session watches stop.
	Stopped() <-chan struct{}
	HasChatReader(harness string) bool
	// ClaudeLogin is the login state, and whether it recovered since the agent
	// error with errorKey. The state is not applicable while unknown.
	ClaudeLogin(errorKey string) (state claudeauth.State, recovered bool)
	// CodexHome is where the rollouts of runTicket's agent are; "" is a session
	// that is no Queue agent.
	CodexHome(runTicket string) (string, error)
	Publish(event, id string)
	// TicketAsk is the open `gx tickets ask` question of a ticket and its state
	// token; ok is false for an unknown address or a ticket with no answerable
	// question.
	TicketAsk(address string) (q ticketlog.Question, state string, ok bool)
	// HeldAsks lists the AskUserQuestion calls a Claude hook holds for a session.
	HeldAsks(session string) []ops.AskHookRequest
	// AskReleased says whether the session handed a dialog showing question
	// back to the terminal.
	AskReleased(session, question string) bool
}

// Config holds the durations and paths the chat reads from the server config.
type Config struct {
	TranscriptMissTTL time.Duration
	ChatPollInterval  time.Duration
	StallThreshold    time.Duration
	CommandListAge    time.Duration
	Env               []string
	StateDir          string
}

// Deps is what New needs.
type Deps struct {
	Config Config
	Source Source
	Log    *slog.Logger
}

// Chat reads session transcripts. Package livereads holds the other session
// reads.
type Chat struct {
	cfg Config
	src Source
	log *slog.Logger

	// chats caches parsed session chats by transcript file.
	chats Cache
	// followers follow the transcripts of chats, by the images they resolve: a
	// follower keeps the messages it parsed with their image ids.
	followers transcript.Idle[chatFollowers]
	// transcripts caches where each conversation's transcript is.
	transcripts filecache.TranscriptPaths
	// authFailures caches the key of the login error each transcript ends in.
	authFailures filecache.AuthFailures
	// reportedUsage caches each transcript's newest reply model and context usage.
	reportedUsage filecache.FileCache[transcript.Usage]
	// codexTurns caches the model and effort on each rollout's newest turn.
	codexTurns filecache.FileCache[codexsession.TurnModel]
	// codexContext caches the context tokens of each rollout's newest token_count.
	codexContext filecache.FileCache[int]
	// codexQuestions caches the open question tool call of each rollout.
	codexQuestions filecache.FileCache[codexQuestionRead]
	// askLogs caches the open AskUserQuestion calls of each Claude transcript.
	askLogs filecache.FileCache[[]loggedQuestion]
	// previews are the log watches of preview cards that lack log data.
	previews previewWatches
	// shellOutputs caches each Claude shell's output file details.
	shellOutputs filecache.FileCache[ShellOutput]
	// subagentFiles caches each Claude subagent transcript's details.
	subagentFiles filecache.FileCache[transcript.SubagentDetails]
	// subagentTasks caches the task records of each subagent file, which
	// hold the calls of a nested subagent.
	subagentTasks filecache.FileCache[[]transcript.TaskRecord]
	// subagentMetas caches each subagent sidecar; subagentScans maps call ids to agent ids per directory.
	subagentMetas filecache.FileCache[subagentMeta]
	subagentScans subagentScan
	// subagentPages caches each Claude subagent file as the chat of its page.
	subagentPages Cache
	// codexChildren caches each Codex subagent rollout's details.
	codexChildren filecache.FileCache[codexChild]
	// reads replaces the enrichers' file readers; tests count reads with them.
	reads taskReads
	// rolloutPath replaces codexsession.RolloutPathIn; tests count lookups with it.
	rolloutPath func(home, conversationID string) (string, bool, error)
	// now is the clock of the task assembler; nil means time.Now. Tests move it.
	now func() time.Time
}

func (c *Chat) clock() time.Time {
	if c.now != nil {
		return c.now()
	}
	return time.Now()
}

// New builds a Chat.
func New(d Deps) *Chat {
	return &Chat{cfg: d.Config, src: d.Source, log: d.Log}
}

// ReadSnapshot reads the chat at path, as the page would see it. sessionDir is
// the session's state dir.
func (c *Chat) ReadSnapshot(path string, kind agentrunner.Kind, ref FlowRef, sessionDir string) (Snapshot, error) {
	return readSnapshot(c, path, kind, ref, transcript.Images{Dir: filepath.Join(sessionDir, ImagesDir)})
}

// readSnapshot is ReadSnapshot with the images it resolves. It is no method:
// Chat is at its method limit.
func readSnapshot(c *Chat, path string, kind agentrunner.Kind, ref FlowRef, images transcript.Images) (Snapshot, error) {
	final := c.src.StepFinal(ref)
	followers := c.followersFor(images)
	// The prompt reads the same path with the fallback off, so a read with it on
	// needs its own entry.
	key := path
	if images.Conversation != "" {
		key += "\x00" + images.Conversation
	}
	return c.chats.readAs(key, path, kind, final, Loader(kind, ref, final, followers))
}

// sessionImages is where a read of the session's chat finds its images.
func sessionImages(dir string, meta Meta) transcript.Images {
	images := transcript.Images{Dir: filepath.Join(dir, ImagesDir)}
	if meta.RestoredAfterRemove {
		images.Conversation = meta.ConversationID
	}
	return images
}

// chatFollowers are the chat followers of one transcript.Images, one per
// transcript format.
type chatFollowers struct {
	claude *transcript.Follower[transcript.ClaudeChat]
	codex  *transcript.Follower[codexsession.FollowedChat]
}

func newFollowers(images transcript.Images, onLine func()) chatFollowers {
	return chatFollowers{
		claude: transcript.NewClaudeChatFollower(images, onLine),
		codex:  codexsession.NewChatFollower(images, hasExecShape, onLine),
	}
}

func (c *Chat) followersFor(images transcript.Images) chatFollowers {
	return c.followers.Get(images.Dir+"\x00"+images.Conversation, c.clock, func() chatFollowers {
		return newFollowers(images, c.reads.chatLine)
	})
}

func refuse(reason, msg string) wire.SessionResult {
	return wire.SessionResult{Refused: true, Reason: reason, Message: msg}
}
