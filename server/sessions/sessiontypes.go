package sessions

import (
	"cmp"
	"encoding/json"
	"time"

	"github.com/elentok/gx/tickets"

	"github.com/elentok/gx/ralphloop/agent"
	"github.com/elentok/gx/server/sessions/chat"
	"github.com/elentok/gx/server/sessions/convrecord"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/chatlink"
	"github.com/elentok/gx/server/wire/progress"
)

// SessionCtx carries server-only options beside a CreateSessionRequest.
type SessionCtx struct {
	// design marks the session Design although Ticket has no map epic yet.
	design bool
	// RemoteControl is the --remote-control name, saved in the meta so resumes
	// keep it whatever the setting says by then.
	RemoteControl string
	// LaunchDesign marks a launch by a design path (Start design, New Design):
	// the tier follows the map's step, and the meta saves LaunchDesign.
	LaunchDesign bool
	// Flow and FlowKey make the session a stepped session of another flow
	// (a Triage: flow triage, key the project name).
	Flow    tickets.Flow
	FlowKey string
	// Model and Effort start the session on a model the person chose, over the
	// tier's; Effort needs a Model.
	Model, Effort string
	// ImagePaths are image files copied into the new session's image folder and
	// pasted before its first prompt.
	ImagePaths []string
	// AutoSends carries the count of the session this one replaces.
	AutoSends int
	// PickDesignTicket makes a Design launch claim the next map ticket and
	// start its first run on that ticket's address, as a Continue does. With
	// no ticket ready, the first prompt stays as asked.
	PickDesignTicket bool
	// PrevDesignTicket is the map ticket the session this one replaces
	// claimed last; while it is still claimed, the pick hands it over again.
	PrevDesignTicket string
	// Initiative identifies the `project:slug` of this plain chat.
	Initiative     string
	InitiativeStep string // Empty for initial shaping.
	// webChat marks the web's new plain chat path.
	webChat bool
}

// SwitchTarget is the model, effort and by-hand flag a rollback restores.
type SwitchTarget struct {
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
	ByHand bool   `json:"by_hand,omitempty"`
}

// sessionMeta is what a session's state dir records about it.
type Meta struct {
	ID      string `json:"id"`
	Harness string `json:"harness"`
	Project string `json:"project"`
	Dir     string `json:"dir"`
	// MadeWorktree marks a Dir gx made for this session, which trustFlag reads.
	MadeWorktree bool   `json:"made_worktree,omitempty"`
	Name         string `json:"name,omitempty"`
	// AutoName marks a fallback name the Display name replaces; a typed name
	// is never replaced.
	AutoName bool   `json:"auto_name,omitempty"`
	Ticket   string `json:"ticket,omitempty"`
	// Flow is the Flow the session runs; empty for a plain session. A Design's
	// key is Ticket (its map address); a Triage's is FlowKey (the project name).
	Flow    tickets.Flow `json:"flow,omitempty"`
	FlowKey string       `json:"flow_key,omitempty"`
	// FixOf is the ticket address (or project name) a Fix agent fixes.
	FixOf string `json:"fix_of,omitempty"`
	// Initiative and InitiativeStep come from SessionCtx.
	Initiative     string `json:"initiative,omitempty"`
	InitiativeStep string `json:"initiative_step,omitempty"`
	// RunTicket is the ticket a Queue agent works on; only ReadableSession sets it.
	RunTicket string `json:"-"`
	// LaunchDesign is set only by a design launch path (`gx agent link` sets Design too).
	LaunchDesign bool `json:"launch_design,omitempty"`
	// HandoffTier is set while a charting handoff's worker model has not yet run well; a crash Resume re-resolves it from the config, any other keeps the launch's model.
	HandoffTier bool `json:"handoff_tier,omitempty"`
	// DesignTicket is the map ticket gx last claimed for this Design's next run; a Continue while it is still claimed hands it over again.
	DesignTicket string `json:"design_ticket,omitempty"`
	// VimRelaunchRun is the Run a Resumer.RestartFresh produced, so a caller restarts once per launch.
	VimRelaunchRun int `json:"vim_relaunch_run,omitempty"`
	// LinkedWorktree is the worktree folder a person linked to this chat.
	LinkedWorktree string `json:"linked_worktree,omitempty"`
	// LinkStars are the chat's starred links, newest star first.
	LinkStars []chatlink.Link `json:"link_stars,omitempty"`
	// RemoteControl is the name a Claude fix-agent session was started with
	// --remote-control under; empty means the flag was never applied.
	RemoteControl string   `json:"remote_control,omitempty"`
	AddDirs       []string `json:"add_dirs,omitempty"` // --add-dir values of the latest launch
	// Tier, Model and Effort are what the session launched under, saved so a
	// resume keeps them whatever the settings say by then. A session from before
	// tiers has none, and its resume passes no model or effort flag.
	Tier   agent.Tier `json:"tier,omitempty"`
	Model  string     `json:"model,omitempty"`
	Effort string     `json:"effort,omitempty"`
	// SwitchedByHand marks a Model and Effort the person chose, so launch args
	// and the charting handoff keep them. All switch fields are omitted when
	// empty, so an older record reads as "no switch pending".
	SwitchedByHand bool `json:"switched_by_hand,omitempty"`
	// SwitchPrev is the rollback target of an unconfirmed switch.
	SwitchPrev *SwitchTarget `json:"switch_prev,omitempty"`
	// SwitchUnconfirmed is set by a switch and cleared by the first model turn.
	SwitchUnconfirmed bool      `json:"switch_unconfirmed,omitempty"`
	SwitchedAt        time.Time `json:"switched_at,omitzero"`
	// FirstPrompt waits for the ready report or the first Idle; it is cleared
	// once typed or on exit.
	FirstPrompt string `json:"first_prompt,omitempty"`
	// FirstPrefilled: the launch passed FirstPrompt as --prefill, so it only needs Enter.
	FirstPrefilled bool `json:"first_prefilled,omitempty"`
	// FirstImages are the saved image ids pasted before FirstPrompt.
	FirstImages []string         `json:"first_images,omitempty"`
	NextPrompt  *wire.NextPrompt `json:"next_prompt,omitempty"`
	// ConversationID is the newest one the harness reported; a resume
	// continues it.
	ConversationID string    `json:"conversation_id"`
	CodexAppServer bool      `json:"codex_app_server,omitempty"`
	CodexTurnID    string    `json:"codex_turn_id,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	// Run counts the session's resumes. A watch records only for the run it
	// was started for, so a stopped holder's late stream end cannot exit the
	// resumed one.
	Run int `json:"run,omitempty"`
	// Cols and Rows are the last size the session's holder started at.
	Cols int `json:"cols,omitempty"`
	Rows int `json:"rows,omitempty"`
	// Status, StatusChangedAt and Exit are the last seen Session status; an
	// empty State is Starting since CreatedAt.
	Status          wire.SessionStatus `json:"status"`
	StatusChangedAt time.Time          `json:"status_changed_at,omitzero"`
	// BlockedAt is when the last block started; it holds across status changes
	// inside the block.
	BlockedAt time.Time `json:"blocked_at,omitzero"`
	Exit      string    `json:"exit,omitempty"`
	Stopped   bool      `json:"stopped,omitempty"`
	// NoResume marks a Stopped session gx ended on purpose (Hold, Archive), so
	// no new session replaces it.
	NoResume bool               `json:"no_resume,omitempty"`
	Unread   wire.SessionUnread `json:"unread,omitzero"`
	// Actionable is the agent-raised one, which the person's next input clears,
	// or a gx-raised one, which it spares. Exit clears either.
	Actionable wire.SessionActionable `json:"actionable,omitzero"`
	// Notices are the non-blocking terminal issues (wire.SessionNotice*) the next
	// clean prompt clears.
	Notices []string `json:"notices,omitempty"`
	// AutoAdvanceOff is the inverse of the switch, so a meta written before the
	// switch existed reads as on.
	AutoAdvanceOff bool `json:"auto_advance_off,omitempty"`
	// AutoAdvanceWaiting marks a countdown that ended while the Claude login
	// blocked: the Continue is sent once it stops blocking. Whoever cancels a
	// countdown clears it on their own copy of the meta, as many of them write
	// that copy after CancelAutoAdvance.
	AutoAdvanceWaiting bool `json:"auto_advance_waiting,omitempty"`
	// AutoQueue is the auto-queue switch; off unless the person turned it on.
	AutoQueue bool `json:"auto_queue,omitempty"`
	// AutoSends counts the auto-advance sends since the person last gave input.
	// A restart keeps it: a restart never sends, so only the next run end reads it.
	AutoSends int `json:"auto_sends,omitempty"`
	// ReportedStep and ReportedTitle are the agent's own report of its Design
	// step; the next idle clears them.
	ReportedStep  string `json:"reported_step,omitempty"`
	ReportedTitle string `json:"reported_title,omitempty"`
	// Progress is the agent's Progress list; nothing clears it at idle.
	Progress *progress.ProgressList `json:"progress,omitempty"`
	// RestoredAt is when the person last Restored the session; RestoreCrashed
	// marks that run crashing within restoreCrashWindow.
	RestoredAt     time.Time `json:"restored_at,omitzero"`
	RestoreCrashed bool      `json:"restore_crashed,omitempty"`
	// RebaseNote is why the design branch was not rebased at open, if it wasn't.
	RebaseNote string `json:"rebase_note,omitempty"`
}

// UnmarshalJSON reads a meta written before flows, which recorded only
// `design: true`, as the design flow.
func (m *Meta) UnmarshalJSON(b []byte) error {
	type plain Meta
	aux := struct {
		*plain
		LegacyDesign bool `json:"design"`
	}{plain: (*plain)(m)}
	if err := json.Unmarshal(b, &aux); err != nil {
		return err
	}
	if m.Flow == "" && aux.LegacyDesign {
		m.Flow = tickets.FlowDesign
	}
	return nil
}

// IsDesign reports whether the session runs the design flow.
func (m Meta) IsDesign() bool { return m.Flow == tickets.FlowDesign }

// IsPlainChat reports whether the session is a chat tied to no flow, ticket or
// fix.
func (m Meta) IsPlainChat() bool { return m.Flow == "" && m.Ticket == "" && m.FixOf == "" }

// OffersHistory is the one History rule: a Design and a plain chat get the
// Sent messages list; every other session gets none.
func (m Meta) OffersHistory() bool { return m.IsDesign() || m.IsPlainChat() }

// IsStepped reports whether the session runs any flow.
func (m Meta) IsStepped() bool { return m.Flow != "" }

// HasNoShowDiff reports whether the session gets no Show diff: it runs a flow,
// or it is a builder session (on a ticket, and not a Fix agent).
func (m Meta) HasNoShowDiff() bool { return m.IsStepped() || (m.Ticket != "" && m.FixOf == "") }

// key is the identity the flow runs on: a Design's map address, a Triage's
// project name.
func (m Meta) key() string {
	if m.IsDesign() {
		return m.Ticket
	}
	return m.FlowKey
}

// FlowRef is the flow the session runs and its key; the zero value for a plain
// session.
func (m Meta) FlowRef() chat.FlowRef { return chat.FlowRef{Flow: m.Flow, Key: m.key()} }

func (m Meta) ConvSession() convrecord.Session {
	return convrecord.Session{ID: m.ID, Dir: m.Dir, Harness: m.Harness, Ticket: m.Ticket, ConversationID: m.ConversationID, Design: m.IsDesign(), Name: m.Name, Flow: string(m.Flow), Initiative: m.Initiative, InitiativeStep: m.InitiativeStep}
}

// CanAutoAdvance is the one rule for whether the session's raised Actionable
// may be sent by the server: the switch is on, it is a derived Continue (not a
// grilling round, not agent- or gx-raised), the session waits for the person,
// whatever its harness. Call sites add their own conditions: the
// detector needs a live turn and the cap, the switch needs no countdown running.
func (m Meta) CanAutoAdvance() bool {
	a := m.Actionable
	return !m.AutoAdvanceOff && a.Derived && !a.Grilling && len(a.Action) > 0 &&
		m.Status.Promptable()
}

// ChatMeta is the part of the meta the chat reads.
func (m Meta) ChatMeta() chat.Meta {
	return chat.Meta{
		ID: m.ID, Harness: m.Harness, Project: m.Project, Dir: m.Dir, Ticket: m.Ticket, FixOf: m.FixOf, RunTicket: m.RunTicket,
		Flow: m.FlowRef(), ConversationID: m.ConversationID, Model: m.Model, Effort: m.Effort,
		Status: m.Status, Exit: m.Exit, RestoreCrashed: m.RestoreCrashed, PlainChat: m.IsPlainChat() && m.RunTicket == "",
		RunStartedAt: cmp.Or(m.RestoredAt, m.CreatedAt), AddDirs: m.AddDirs, LinkStars: m.LinkStars,
	}
}

func (m Meta) Info() wire.SessionInfo {
	info := wire.SessionInfo{
		ID:                 m.ID,
		Name:               m.Name,
		AutoName:           m.AutoName,
		Project:            m.Project,
		Dir:                m.Dir,
		Harness:            m.Harness,
		Ticket:             m.Ticket,
		Design:             m.IsDesign(),
		Flow:               string(m.Flow),
		FlowKey:            m.key(),
		FixOf:              m.FixOf,
		OffersHistory:      m.OffersHistory(),
		Status:             m.Status,
		StatusChangedAt:    m.StatusChangedAt,
		CodexTurnID:        m.CodexTurnID,
		RunStartedAt:       cmp.Or(m.RestoredAt, m.CreatedAt),
		Exit:               m.Exit,
		Stopped:            m.Stopped,
		Unread:             m.Unread,
		Actionable:         m.Actionable,
		Notices:            m.Notices,
		AutoAdvance:        !m.AutoAdvanceOff,
		AutoAdvanceWaiting: m.AutoAdvanceWaiting && m.CanAutoAdvance(),
		AutoQueue:          m.AutoQueue,
		ReportedStep:       m.ReportedStep,
		ReportedTitle:      m.ReportedTitle,
		Progress:           m.Progress,
		RebaseNote:         m.RebaseNote,
		Tier:               m.Tier,
		Model:              m.Model,
		Effort:             m.Effort,
		FirstPromptPending: m.FirstPrompt != "",
		Next:               m.NextPrompt,
	}
	info.LinkedWorktree = m.LinkedWorktree
	if m.MadeWorktree && m.IsPlainChat() {
		info.OwnWorktree = m.Dir
	}
	if st := m.Status; st.State == wire.SessionBlocked {
		info.Actionable = wire.SessionActionable{Kind: st.Kind, Reason: cmp.Or(st.Message, st.Kind, wire.SessionBlocked)}
	}
	if info.Status.State == "" {
		info.Status.State = wire.SessionStarting
	}
	if info.StatusChangedAt.IsZero() {
		info.StatusChangedAt = m.CreatedAt
	}
	return info
}
