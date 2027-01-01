package wire

import (
	"time"

	"github.com/elentok/gx/server/wire/chatlink"
	"github.com/elentok/gx/server/wire/mockreview"
	"github.com/elentok/gx/server/wire/subagent"
)

// EventSessionChanged announces a new or changed interactive session; its
// Address is the session id.
const EventSessionChanged = "session-changed"

// Refusal reasons of the interactive-session writes.
const (
	ReasonSessionBadRequest     = "bad-request"
	ReasonSessionUnknownHarness = "unknown-harness"
	ReasonSessionHarnessMissing = "harness-missing"
	ReasonSessionUnknown        = "unknown-session"
	ReasonSessionLive           = "session-live"
	ReasonSessionNotLive        = "session-not-live"
	ReasonSessionNotIdle        = "session-not-idle"
	ReasonSessionNoAction       = "no-action"
	ReasonSessionDirGone        = "dir-gone"
	ReasonSessionNoResume       = "no-resume"
	ReasonSessionNotDesign      = "not-design-session"
	ReasonSessionNameTaken      = "name-taken"
	ReasonSessionQueue          = "queue-session"
	ReasonSessionNotPlain       = "not-plain-session"
	ReasonSessionNotWorktree    = "not-a-worktree"
	ReasonSessionNoLink         = "link-not-listed"
	// ReasonSessionFirstPromptPending refuses Send next while gx still holds the first prompt.
	ReasonSessionFirstPromptPending = "first-prompt-pending"
	// ReasonSessionNextSlash refuses a join with a Next prompt when either text is a slash command.
	ReasonSessionNextSlash = "next-prompt-slash"
	// ReasonSessionNotDeliveryCard refuses Dismiss of a card that is not a delivery failure.
	ReasonSessionNotDeliveryCard = "not-delivery-card"
	// ReasonSessionNoCard refuses Dismiss of a session that shows no card.
	ReasonSessionNoCard = "no-card"
	// ReasonSessionBadName is ops.ProjectRefusedBadName, so the public contract has one value.
	ReasonSessionBadName = "bad-name"
	// ReasonSessionCodexV1 refuses a Codex Design whose writer or own model is a
	// v1 multi-agent model: gx would read its writers' state wrong. The result
	// names the Role and the Model.
	ReasonSessionCodexV1 = "codex-v1-model"
	// ReasonSessionNoProject refuses a Restore of a chat whose project is not registered.
	ReasonSessionNoProject = "project-not-registered"
	// ReasonSessionWorktreeExists refuses a taken worktree name (folder or
	// branch); only that, as the skill retries on it.
	ReasonSessionWorktreeExists = "worktree-exists"
	// ReasonSessionUnarchiveFailed refuses a Restore whose `codex unarchive` failed; a later try may work.
	ReasonSessionUnarchiveFailed = "unarchive-failed"
)

// SessionResult.Role of a ReasonSessionCodexV1 refusal.
const (
	CodexRoleWorker = "worker"
	CodexRoleDesign = "design"
)

// SessionSwitchRequest is the body of POST /v1/sessions/switch. State is the web
// token of SessionRequest. gx checks neither Model nor Effort: the harness
// decides what is valid.
type SessionSwitchRequest struct {
	ID     string `json:"id"`
	State  string `json:"state,omitempty"`
	Model  string `json:"model"`
	Effort string `json:"effort,omitempty"`
}

// SessionRenameRequest is the body of POST /v1/sessions/rename.
type SessionRenameRequest struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// SessionLinkWorktreeRequest is the body of POST /v1/sessions/link-worktree.
type SessionLinkWorktreeRequest struct {
	ID    string `json:"id"`
	Path  string `json:"path,omitempty"`
	Clear bool   `json:"clear,omitempty"`
}

// SessionNoticeRequest is the body of POST /v1/sessions/dismiss-notice.
type SessionNoticeRequest struct {
	ID   string `json:"id"`
	Kind string `json:"kind"`
}

// Session states, as SessionStatus.State.
const (
	SessionStarting    = "starting"
	SessionWorking     = "working"
	SessionIdle        = "idle"
	SessionBlocked     = "blocked"
	SessionRateLimited = "rate-limited"
	SessionExited      = "exited"
)

// How an Exited session ended, as SessionInfo.Exit.
const (
	SessionExitClean   = "clean"
	SessionExitCrashed = "crashed"
)

// AutoAdvanceRequest is the body of POST /v1/sessions/auto-advance. State is
// the web's session state token. Off, not On, so a body without it leaves the
// switch on.
type AutoAdvanceRequest struct {
	ID    string `json:"id"`
	State string `json:"state,omitempty"`
	Off   bool   `json:"off,omitempty"`
}

// AutoQueueRequest is the body of POST /v1/sessions/auto-queue. State is the
// web's session state token.
type AutoQueueRequest struct {
	ID    string `json:"id"`
	State string `json:"state,omitempty"`
	On    bool   `json:"on,omitempty"`
}

// SessionChatMessage is one visible message of a session's conversation. ID is
// the transcript line's uuid.
type SessionChatMessage struct {
	ID   string    `json:"id"`
	Role string    `json:"role"` // transcript.ChatRoleAgent or ChatRolePerson
	Kind string    `json:"kind"` // text, prompt, command, output, tools, compacted or interrupted
	Text string    `json:"text"`
	At   time.Time `json:"at"`
	// ToolCount and LastTool describe a tools entry, which folds a run of tool
	// calls and carries no Text.
	ToolCount int    `json:"tool_count,omitempty"`
	LastTool  string `json:"last_tool,omitempty"`
	// Calls is one line per folded tool call: the tool and its command or target.
	Calls         []string                  `json:"calls,omitempty"`
	SubagentCalls []SessionChatSubagentCall `json:"subagent_calls,omitempty"`
	// Images are the Prompt images a person message carries, in chip order.
	Images []SessionChatImage `json:"images,omitempty"`
	// Slides are the slides a person message was sent from.
	Slides []SlideContext `json:"slides,omitempty"`
	// Files are the Prompt files a person message names; its Text has no paths.
	Files []PromptFile `json:"files,omitempty"`
}

type SessionChatSubagentCall struct {
	Index       int    `json:"index"`
	CallID      string `json:"call_id"`
	Type        string `json:"type,omitempty"`
	Description string `json:"description,omitempty"`
	// State is a SubagentCall* value on a session's chat reads. Empty means a
	// subagent page read, and the web UI links such a call.
	State string `json:"state,omitempty"`
}

// What the chat read knows about the subagent of a call.
const (
	SubagentCallRunning  = "running"
	SubagentCallFinished = "finished"
	SubagentCallNoRecord = "no_record"
)

// SessionChatImage is one image of a chat message. ID names the saved image
// the serve route returns; Placeholder is set instead when the file is outside
// the session's images folder or gone.
type SessionChatImage struct {
	ID          string `json:"id,omitempty"`
	Placeholder bool   `json:"placeholder,omitempty"`
}

// SessionTranscriptResponse locates a session's conversation file. Harness
// and ConversationID are the session's own, so they are set even when Found is
// false.
type SessionTranscriptResponse struct {
	Harness        string `json:"harness"`
	ConversationID string `json:"conversation_id"`
	Path           string `json:"path"`
	Found          bool   `json:"found"`
}

// SessionChatResponse is the visible messages of a session's newest
// conversation. ConversationID changes after a /clear. Unsupported marks a
// session of a harness that has no chat; its Messages stay empty. Truncated
// says earlier messages were cut to fit maxChatMessages. Questions holds the
// cards the person has not answered, among them a Grilling round the agent
// ended its last turn with; Next is the run-end line of that turn.
type SessionChatResponse struct {
	ConversationID string               `json:"conversation_id"`
	Messages       []SessionChatMessage `json:"messages"`
	Unsupported    bool                 `json:"unsupported,omitempty"`
	Truncated      bool                 `json:"truncated,omitempty"`
	// Questions lists the Question cards shown, live blocker first; never null.
	Questions []QuestionCard `json:"questions"`
	Next      *SessionNext   `json:"next"`
	// Tasks is the open Task group, ordered by start; absent when none is open.
	Tasks []SessionTask `json:"tasks,omitempty"`
	// Current is the newest call in flight, Others the older ones, newest first.
	Current *SessionInFlightTool  `json:"current,omitempty"`
	Others  []SessionInFlightTool `json:"others,omitempty"`
	Links   []chatlink.Link       `json:"links"` // newest mention first; never null
	// Failure is the session's, as on its SessionInfo.
	Failure *SessionFailure `json:"failure,omitempty"`
	// Unreadable marks a Codex conversation that has turns but no message gx
	// could read; CodexVersion is the Codex that wrote it.
	Unreadable   bool   `json:"unreadable,omitempty"`
	CodexVersion string `json:"codex_version,omitempty"`
	// Archived marks a Codex conversation whose rollout is a .jsonl.zst: the
	// messages stay empty until the archive route decodes it.
	Archived bool `json:"archived,omitempty"`
	// Subagent is the header of the page a read with subagent= answers; absent
	// without it. Messages, Current and Others then belong to the subagent.
	Subagent *subagent.SessionSubagent `json:"subagent,omitempty"`
}

// SessionCommandEntry is one row of the command menu. Name has no leading
// "/" or "$".
type SessionCommandEntry struct {
	Name        string   `json:"name"`
	ArgHint     string   `json:"arg_hint"`
	Description string   `json:"description"`
	Source      string   `json:"source"` // built-in, skill or mcp
	Aliases     []string `json:"aliases"`
}

// SessionCommandsResponse is the menu for one session or project dir. Degraded
// means the harness did not answer and Entries are only the built-ins.
type SessionCommandsResponse struct {
	Entries  []SessionCommandEntry `json:"entries"`
	Degraded bool                  `json:"degraded"`
}

// Kinds of SessionFailure, not named SessionFailure*: tygo's enum for the struct.
const (
	FailureKindCrashed   = "crashed"
	FailureKindEnded     = "ended"
	FailureKindAuth      = "auth"
	FailureKindRateLimit = "rate-limit"
	FailureKindStalled   = "stalled"
	FailureKindBlocked   = "blocked"
)

// FailureLogin is an auth failure's login row; "retry" is any a Retry may fix.
type FailureLogin string

const (
	FailureLoginLoggedOut      FailureLogin = "logged-out"
	FailureLoginKeychainLocked FailureLogin = "keychain-locked"
	FailureLoginRetry          FailureLogin = "retry"
)

// SessionFailure is why a session needs the person. Recrashed: a Restore crashed.
type SessionFailure struct {
	Kind      string       `json:"kind"`
	Why       string       `json:"why,omitempty"`
	Label     string       `json:"label"`
	Text      string       `json:"text,omitempty"`
	Recrashed bool         `json:"recrashed,omitempty"`
	Login     FailureLogin `json:"login,omitempty"`
}

// Refusals of the web-only subagent watch write (public contract).
const ReasonSubagentWatchUnknownClient, ReasonUnknownSubagent = "subagent-watch-unknown-client", "unknown-subagent"

// ReasonFocusNotConnected: no open event stream, so the report would not expire.
const ReasonFocusNotConnected = "not-connected"

// EventSessionFocus asks a TUI to show a session; its Address is the session
// id and its Client the TUI.
const EventSessionFocus = "session-focus"

// FocusReport is a TUI's or web page's focus, the session it has on screen
// (empty for none) and its terminal app. Client names its event stream
// (/v1/events?client=); the report counts only while that stream is open.
type FocusReport struct {
	Client      string `json:"client"`
	Focused     bool   `json:"focused,omitempty"`
	Session     string `json:"session,omitempty"`
	TermProgram string `json:"term_program,omitempty"`
	// Card: the page shows the session's subagent activity, on its working card or writer cards.
	Card bool `json:"card,omitempty"`
	// Seq grows within one client; an older web report is ignored.
	Seq int64 `json:"seq,omitempty"`
	// Tab marks a tab-level report: only Focused counts, as the tab's visibility. Session and Card are ignored.
	// The page-level reports of the agent and design pages come and go, so they cannot say whether the tab is open.
	Tab bool `json:"tab,omitempty"`
	// Web marks a web tab's report. Only the web mux sets it, never the body.
	Web bool `json:"-"`
}

// ReasonSessionReadOnly refuses input to a Queue agent: its loop owns it. Only
// the web attach takes input, after Enable typing and while it is Blocked.
const ReasonSessionReadOnly = "session-read-only"

// ReasonKeysNotDelivered: a guarded send left the session Blocked.
const ReasonKeysNotDelivered = "not-delivered"

// SessionKeysRequest is the body of POST /v1/sessions/keys. Exactly one input
// is set: Key (a named key) or Text (typed without Enter). OnlyBlocked sends
// only while the session is Blocked, and waits for it to leave Blocked.
type SessionKeysRequest struct {
	ID          string `json:"id"`
	Key         string `json:"key,omitempty"`
	Text        string `json:"text,omitempty"`
	OnlyBlocked bool   `json:"only_blocked,omitempty"`
	// Permission ("allow" or "deny") answers the permission dialog the session
	// is Blocked on, by the answer logic the Queue uses. RequestID, when set,
	// must be the dialog on screen.
	Permission string `json:"permission,omitempty"`
	RequestID  string `json:"request_id,omitempty"`
	// Settle asks for the screen after the send, read until it stops changing,
	// in SessionResult.Rows. OnlyBlocked and Permission requests ignore it.
	Settle bool `json:"settle,omitempty"`
}

// AttachKey is one key press a web client sends through its holder attach.
type AttachKey struct {
	Code int    `json:"code"`
	Text string `json:"text,omitempty"`
	Mod  int    `json:"mod,omitempty"`
}

// SessionAttachRequest is the body of the web attach routes. Client names one
// browser tab. Key and Paste are the input of POST /v1/sessions/attach/input;
// exactly one is set. EnableTyping says the person confirmed Enable typing,
// which a Queue agent requires; other sessions ignore it.
type SessionAttachRequest struct {
	ID           string     `json:"id"`
	Client       string     `json:"client"`
	Key          *AttachKey `json:"key,omitempty"`
	Paste        string     `json:"paste,omitempty"`
	EnableTyping bool       `json:"enable_typing,omitempty"`
}

// Types of SessionAttachEvent.
const (
	AttachEventExit = "exit"
	// AttachEventOwner reports who owns the input, first on an attach and on every change.
	AttachEventOwner = "owner"
	// AttachEventBlocked says this client's input was dropped because it is not the owner.
	AttachEventBlocked = "blocked"
)

// SessionAttachEvent is one message of a web client's attach event stream. Code
// belongs to an exit. Self, GX and Held belong to an owner report: Self when
// this client owns the input, GX when gx does, neither when another client does.
// Held when gx is typing, so a take-over is ignored; it comes with GX.
type SessionAttachEvent struct {
	Type string `json:"type"`
	Code int    `json:"code,omitempty"`
	Self bool   `json:"self,omitempty"`
	GX   bool   `json:"gx,omitempty"`
	Held bool   `json:"held,omitempty"`
}

// Kinds of SessionPermissionResponse.
const (
	PermissionKindPrompt     = "prompt"
	PermissionKindPlan       = "plan"
	PermissionKindUnreadable = "unreadable"
)

// SessionPermissionResponse is the dialog a Blocked session waits on, read by
// the server so the page never parses a screen. RequestID is what a permission
// answer sends back; it is empty when Kind is unreadable.
type SessionPermissionResponse struct {
	Kind      string `json:"kind"`
	Text      string `json:"text"`
	RequestID string `json:"request_id"`
}

// Refusal reasons of the session prompt route, beside the session ones.
const (
	ReasonPromptHarnessNotSupported = "harness-not-supported"
	ReasonPromptPrefixNotAllowed    = "prefix-not-allowed"
	ReasonPromptTextTooLong         = "text-too-long"
)

// Refusal reasons of POST /v1/sessions/images.
const (
	ReasonImageTypeNotAllowed = "image-type-not-allowed"
	ReasonImageTooLarge       = "image-too-large"
	// ReasonImageNotFound is the delete of an image that is not in the
	// session's folder (never saved, or already deleted).
	ReasonImageNotFound = "image-not-found"
	// ReasonImageSent is the delete, or a second send, of an image a prompt
	// already pasted.
	ReasonImageSent = "image-sent"
	// ReasonImageTooMany is a prompt naming more than MaxPromptImages images.
	ReasonImageTooMany = "too-many-images"
)

// MaxPromptImages caps the images one prompt may carry.
const MaxPromptImages = 10

// SessionImageRequest is the body of POST /v1/sessions/images/delete: Image is
// the id an upload returned.
type SessionImageRequest struct {
	ID    string `json:"id"`
	Image string `json:"image"`
}

// SessionImageResult is the answer of POST /v1/sessions/images. ID names the
// saved Prompt image; Name is its file name in the session's images folder.
type SessionImageResult struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
	// Size is set on the files in a map's list, and tells them from its images.
	Size    *int64 `json:"size,omitempty"`
	Refused bool   `json:"refused,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// PromptFile is a file in an id list or a chat message; Size is nil when the file is missing.
type PromptFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Size *int64 `json:"size,omitempty"`
}

// NextPrompt is what a person queued mid-turn; Held skips the Idle edge, Parts are joined sends.
type NextPrompt struct {
	Text   string   `json:"text"`
	Images []string `json:"images,omitempty"`
	// Files are the ids in Images that are files.
	Files []PromptFile `json:"files,omitempty"`
	Held  bool         `json:"held,omitempty"`
	Parts []string     `json:"parts,omitempty"`
	// Slides holds one entry per send, nil for a send without a slide.
	Slides []*SlideContext `json:"slides,omitempty"`
}

// SessionPromptRequest is the body of POST /v1/sessions/prompt. LastMessage is
// the id of the last chat message the page saw; the web mux refuses a send once
// the transcript has moved past it.
type SessionPromptRequest struct {
	// SendNext keeps Text as the Next prompt when a turn is running; a promptable
	// session takes it as a plain send, without the stale check.
	SendNext    bool   `json:"send_next,omitempty"`
	ID          string `json:"id"`
	Text        string `json:"text"`
	LastMessage string `json:"last_message,omitempty"`
	// RetryRateLimit is the session state token of a failed Codex Design turn.
	// The server reads the text to replay from that turn.
	RetryRateLimit string `json:"retry_rate_limit,omitempty"`
	// Continue replaces Text: the server types /clear and /gx-design <epic>.
	Continue bool `json:"continue,omitempty"`
	// Promote replaces Text with the gx-promote-to-design skill command. It is
	// for a plain session only, and excludes Continue.
	Promote bool `json:"promote,omitempty"`
	// Images are the ids of saved Prompt images, in attach order. gx pastes
	// each before Text. The 32 KB cap counts Text only.
	Images []string `json:"images,omitempty"`
	// Slide is the slide the Agent is told about after Text; see slidecontext.
	Slide *SlideContext `json:"slide,omitempty"`
	// Huh names the Grilling questions of the round that Text sends as Huh?.
	Huh []SessionHuh `json:"huh,omitempty"`
	// SentText, when set, is the text saved as the Sent entry in place of Text:
	// a Round answer saves the note the person typed, not the round text the
	// server built. Server-side only, never on the wire.
	SentText *string `json:"-"`
}

// SessionHuh is a question sent as Huh?: the card's body and title.
type SessionHuh struct {
	Question string `json:"question"`
	Title    string `json:"title"`
}

// Refusal reasons of POST /v1/sessions/answer, beside ReasonStale.
const ReasonAnswerSourceNotSupported = "source-not-supported"

// Refusal reasons of an answer to a codex-question card. NotReady and Mismatch
// sent no key, so the card keeps its retry; Stopped sent some, so the card
// disables Submit for that call and points to Screen.
const (
	ReasonCodexNotReady = "codex-not-ready"
	ReasonCodexMismatch = "codex-mismatch"
	ReasonCodexStopped  = "codex-stopped"
)

// SessionAnswerRequest is the body of POST /v1/sessions/answer: the answer to
// one Question card, named by its source and id. Answers line up with the
// card's questions by position; a missing or empty one is unanswered. Note is
// the note on the whole round. LastMessage guards the web mux like the prompt
// route's.
type SessionAnswerRequest struct {
	ID          string          `json:"id"`
	Source      string          `json:"source"`
	CardID      string          `json:"card_id"`
	Answers     []SessionAnswer `json:"answers,omitempty"`
	Note        string          `json:"note,omitempty"`
	Images      []string        `json:"images,omitempty"`
	LastMessage string          `json:"last_message,omitempty"`
	// Release hands a claude-dialog card back to Claude's terminal dialog.
	Release bool `json:"release,omitempty"`
	// ChatAbout declines a claude-dialog card that has previews so the person
	// can talk about it first. Only the answers' notes are sent.
	ChatAbout bool `json:"chat_about,omitempty"`
}

// SessionAnswer is the answer to one question of a card: the picked option id
// (or "yes"/"no"), typed text, a per-question note, or the Huh? mark. Choices
// are the picked option ids of a multi-select question.
type SessionAnswer struct {
	Choice  string   `json:"choice,omitempty"`
	Choices []string `json:"choices,omitempty"`
	Text    string   `json:"text,omitempty"`
	Note    string   `json:"note,omitempty"`
	Huh     bool     `json:"huh,omitempty"`
}

// SessionRoundOption is one choice of an options card.
type SessionRoundOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Consequence string `json:"consequence,omitempty"`
	// Text marks a row the person types into; only a card's options set it.
	Text bool `json:"text,omitempty"`
}

// SessionRoundCard is one question of a Grilling round. Kind is yes-no,
// options, multi-select or text; Note says why a card fell back to text.
type SessionRoundCard struct {
	Label       string               `json:"label"` // the header's question id without the Q: "8", or "8b"
	Title       string               `json:"title"`
	Body        string               `json:"body"`
	Kind        string               `json:"kind"`
	Yes         string               `json:"yes,omitempty"`
	No          string               `json:"no,omitempty"`
	Options     []SessionRoundOption `json:"options,omitempty"`
	Recommended string               `json:"recommended,omitempty"`
	// RecommendedIDs is the recommendation of a multi-select round card.
	RecommendedIDs []string       `json:"recommended_ids,omitempty"`
	Links          []QuestionLink `json:"links,omitempty"`
	Note           string         `json:"note,omitempty"`
}

// Question card sources.
const (
	CardSourceClaudeDialog = "claude-dialog"
	CardSourceCodex        = "codex-question"
	CardSourcePermission   = "permission"
	CardSourceRound        = "round"
	CardSourceTicketAsk    = "ticket-ask"
)

// QuestionCardOption is one choice of a card question.
type QuestionCardOption struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	Consequence string `json:"consequence,omitempty"`
	// Text marks a row the person types into: the card needs text before Submit.
	Text bool `json:"text,omitempty"`
	// Preview is the mock or code a single-select option shows beside it.
	Preview string `json:"preview,omitempty"`
}

// QuestionCardQuestion is one question of a card. Kind is yes-no, options,
// multi-select or text; Note says why a question fell back to text.
type QuestionCardQuestion struct {
	Kind    string               `json:"kind"`
	Label   string               `json:"label,omitempty"`
	Title   string               `json:"title"`
	Body    string               `json:"body"`
	Yes     string               `json:"yes,omitempty"`
	No      string               `json:"no,omitempty"`
	Options []QuestionCardOption `json:"options,omitempty"`
	// Highlighted is the option whose preview a preview card read off the screen.
	Highlighted string `json:"highlighted,omitempty"`
	Recommended string `json:"recommended,omitempty"`
	// RecommendedIDs is the recommendation of a multi-select round card.
	RecommendedIDs []string       `json:"recommended_ids,omitempty"`
	Links          []QuestionLink `json:"links,omitempty"`
	Note           string         `json:"note,omitempty"`
	// Question is a Codex question's raw text without the Title's header, unshown.
	Question string                      `json:"question,omitempty"`
	Pictures []mockreview.ComparePicture `json:"pictures,omitempty"`
}

// QuestionCard is one source item the person answers: a hook dialog, a Codex
// call, a permission or plan prompt, a ticket ask or one printed round. ID is
// stable across reads and new for a new item.
type QuestionCard struct {
	Source    string                 `json:"source"`
	ID        string                 `json:"id"`
	Questions []QuestionCardQuestion `json:"questions"`
	// Fallback marks a claude-dialog card read off the screen: it has no hook to
	// release and takes no note.
	Fallback bool `json:"fallback,omitempty"`
	// DialogID is a permission card's screen dialog id, which a Queue answer
	// sends to the runner. Server only.
	DialogID string `json:"-"`
}

// SessionNext is the Actionable a gx-design run-end line raises.
type SessionNext struct {
	Action SessionActionable `json:"action"`
}

// SessionTask is one task of the Task group the agent waits on. Kind is
// transcript.TaskKindShell, ...Monitor, ...Subagent or ...Call. Times are
// time.RFC3339. A finished task with NoDuration has no FinishedAt: an exited
// session, an earlier run or the age-out ended it. Outcome is success, failure
// or killed, empty for none. The rest are details by kind.
type SessionTask struct {
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	CallID      string `json:"call_id,omitempty"`
	StartedAt   string `json:"started_at"`
	Finished    bool   `json:"finished,omitempty"`
	FinishedAt  string `json:"finished_at,omitempty"`
	Outcome     string `json:"outcome,omitempty"`
	NoDuration  bool   `json:"no_duration,omitempty"`
	Command     string `json:"command,omitempty"`
	ExitCode    *int   `json:"exit_code,omitempty"`
	OutputBytes int64  `json:"output_bytes,omitempty"`
	LastLine    string `json:"last_line,omitempty"`
	Model       string `json:"model,omitempty"`
	Tokens      int    `json:"tokens,omitempty"`
	ToolCalls   int    `json:"tool_calls,omitempty"`
	CurrentCall string `json:"current_call,omitempty"`
	// CurrentCallPath is the end of CurrentCall that names a file, for a view
	// that shortens a path from its start.
	CurrentCallPath string `json:"current_call_path,omitempty"`
	EventCount      int    `json:"event_count,omitempty"`
	LastEventAt     string `json:"last_event_at,omitempty"`
}

// SessionInFlightTool is a tool call the agent is running right now. Kind is
// transcript.InFlightShell, ...Agent, ...Search or ...Other. Path is the end of
// Label that names a file, empty for a tool with none.
type SessionInFlightTool struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	Path  string `json:"path,omitempty"`
}

// SessionScreenResponse is a session's screen as plain text rows, without
// colours: the live holder's, or the one saved when the session exited.
type SessionScreenResponse struct {
	Rows []string `json:"rows"`
}

// RemoveExitedRequest is one sweep of every Exited session. DryRun lists them
// without deleting.
type RemoveExitedRequest struct {
	DryRun bool `json:"dry_run,omitempty"`
}

// RemoveExitedResult lists the ids a sweep removed, or with DryRun would.
type RemoveExitedResult struct {
	Removed []string `json:"removed"`
	DryRun  bool     `json:"dry_run,omitempty"`
}

// SessionRequest names the session a write acts on. State is the token the web
// sends with a Restore, interrupt or Design open; see SessionStateToken. Only the
// web mux checks it (see checkDesignWrite): the plain mux ignores State, and on
// the web mux an empty State never matches a token, so it is refused as stale.
type SessionRequest struct {
	ID    string `json:"id"`
	State string `json:"state,omitempty"`
}

// SessionResumeRequest is the body of POST /v1/sessions/resume. State is the
// web token of SessionRequest. A Model is saved on the session as hand-chosen;
// Effort needs a Model. Workspace is where a restored removed chat goes: the
// active workspace is known only to the client, and missing means Default.
type SessionResumeRequest struct {
	ID        string `json:"id"`
	State     string `json:"state,omitempty"`
	Model     string `json:"model,omitempty"`
	Effort    string `json:"effort,omitempty"`
	Workspace string `json:"workspace,omitempty"`
	// Dir or Worktree is where a plain chat whose folder is gone continues, with
	// the meaning they have on a web create: Worktree replaces Dir.
	Dir      string `json:"dir,omitempty"`
	Worktree string `json:"worktree,omitempty"`
}

// SessionTarget is one session of a stop or remove. State is the web-only row
// token (see SessionRowToken); the plain route sends none and ignores it.
type SessionTarget struct {
	ID    string `json:"id"`
	State string `json:"state,omitempty"`
}

// SessionTargetsRequest stops or removes many sessions. Yes confirms, for the
// whole request, a remove that stops a live session.
type SessionTargetsRequest struct {
	Targets []SessionTarget `json:"targets"`
	Yes     bool            `json:"yes,omitempty"`
}

// StaleRowMessage is the message of a web target whose row changed since it was selected.
const StaleRowMessage = "changed, reselect"
