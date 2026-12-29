package wire

import "time"

// EventWorkspacesChanged announces that a workspace, a membership or a hold mark changed.
const EventWorkspacesChanged = "workspaces-changed"

// EventProjectsChanged announces that a project was added, removed or pointed
// at another repo, or that its check config was saved.
const EventProjectsChanged = "projects-changed"

// EventDesignDraftsChanged announces that a Design draft row was created, changed or deleted. The address is "".
const EventDesignDraftsChanged = "design-drafts-changed"

// EventChatDraftsChanged announces that a chat draft row was created, changed or deleted. The address is "".
const EventChatDraftsChanged = "chat-drafts-changed"

// EventScratchpadChanged announces that the Scratchpad was saved. The address is "".
const EventScratchpadChanged = "scratchpad-changed"

// DesignDraftRow is one draft in the snapshot: a sidebar row, with no prompt text or images.
type DesignDraftRow struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Project   string    `json:"project"`
	Slug      string    `json:"slug"`
	EditedAt  time.Time `json:"edited_at"`
	Workspace string    `json:"workspace"`
	// MemberKey is the workspace membership key of this draft.
	MemberKey string `json:"member_key"`
	Starred   bool   `json:"starred,omitempty"`
}

// ChatDraftRow is one chat draft in the snapshot: what the sidebar row shows.
// It carries no brief.
type ChatDraftRow struct {
	ID        string    `json:"id"`
	Label     string    `json:"label"`
	Project   string    `json:"project"`
	Harness   string    `json:"harness"`
	EditedAt  time.Time `json:"edited_at"`
	Workspace string    `json:"workspace"`
	// MemberKey is the workspace membership key of this draft.
	MemberKey string `json:"member_key"`
	Starred   bool   `json:"starred,omitempty"`
}

// ProjectWorktrees is one project in the /v1/projects/worktrees payload: its
// repo root, the dirs of its other worktrees and the model each tier runs under
// for the chat harness (empty when that tier inherits the CLI's own setting).
type ProjectWorktrees struct {
	Project   string            `json:"project"`
	Root      string            `json:"root"`
	Worktrees []string          `json:"worktrees"`
	Tiers     map[string]string `json:"tiers"`
	// TierModels holds configured models by harness and tier.
	TierModels map[string]map[string]string `json:"tier_models,omitempty"`
	// TierEfforts holds configured efforts by harness and tier.
	TierEfforts map[string]map[string]string `json:"tier_efforts,omitempty"`
}

// Tip is one entry of the tips page. Folders is filled by the call for tips
// that point at the project worktree folders.
type Tip struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Body     string   `json:"body"`
	Platform string   `json:"platform"` // GOOS value the tip applies to
	Folders  []string `json:"folders,omitempty"`
}

// Workspace is one workspace as the list and the snapshot show it.
type Workspace struct {
	Name    string `json:"name"`
	Default bool   `json:"default,omitempty"`
	Members int    `json:"members"`
	// NeedsYou counts the workspace's Needs-you cards; filled in by the server, 0 when none.
	NeedsYou int `json:"needs_you,omitempty"`
	// View is the sidebar's on-top, group and sort setting.
	View WorkspaceView `json:"view,omitzero"`
}

// WorkspaceList is the workspaces in order.
type WorkspaceList struct {
	Workspaces []Workspace `json:"workspaces"`
}

// WorkspaceRequest is a workspace write: Name is the workspace acted on, To the
// new name of a rename. Key is the Design, epic or chat a move or remove acts
// on (a remove; Name is the target workspace of a move); Targets are the keys a move acts on;
// Order is the full new order of a reorder.
// View is the view a view write sets on Name.
type WorkspaceRequest struct {
	Name    string        `json:"name"`
	To      string        `json:"to,omitempty"`
	Key     string        `json:"key,omitempty"`
	Targets []string      `json:"targets,omitempty"`
	Order   []string      `json:"order,omitempty"`
	View    WorkspaceView `json:"view,omitzero"`
}

// Where a session sits in the sidebar.
const (
	PlacementChat  = "chat"
	PlacementEpic  = "epic"
	PlacementOther = "other"
)

// SessionPlacement says where one session sits: a chat (with its workspace
// name), under an epic (that epic's address), or in Other.
type SessionPlacement struct {
	Session   string `json:"session"`
	Kind      string `json:"kind"`
	Workspace string `json:"workspace,omitempty"`
	Epic      string `json:"epic,omitempty"`
	// Starred is set on a chat placement only.
	Starred bool `json:"starred,omitempty"`
}

// WorkspaceResult is a workspace write: the list after it, or a refusal.
type WorkspaceResult struct {
	Workspaces []Workspace `json:"workspaces,omitempty"`
	Refused    bool        `json:"refused,omitempty"`
	Reason     string      `json:"reason,omitempty"`
	Message    string      `json:"message,omitempty"`
}

// HoldRequest holds or unholds Designs or epics. Yes confirms, for the whole
// request, that holding exits a Design's live sessions. DryRun runs every rule
// and writes nothing.
type HoldRequest struct {
	Targets []string `json:"targets"`
	Yes     bool     `json:"yes,omitempty"`
	DryRun  bool     `json:"dry_run,omitempty"`
}

// Refusal reasons of hold. The queued text is asserted by the web.
const (
	ReasonHoldQueued      = "hold-queued"
	ReasonHoldNotHoldable = "hold-not-holdable"
	ReasonHoldUnknown     = "hold-unknown"
	ReasonNotOnHold       = "not-on-hold"
	HoldQueuedText        = "Remove it from the queue first"
)

// HoldQueuedSliceText is the queue refusal of a split Design: it names the last queued Slice.
func HoldQueuedSliceText(slice string) string { return "Remove " + slice + " from the queue first" }

// Refusal reasons of the workspace writes.
const (
	ReasonWorkspaceBlankName    = "workspace-blank-name"
	ReasonWorkspaceNameTaken    = "workspace-name-taken"
	ReasonWorkspaceUnknown      = "workspace-unknown"
	ReasonWorkspaceDefaultFixed = "workspace-default-fixed"
	ReasonWorkspaceBadOrder     = "workspace-bad-order"
	ReasonWorkspaceBlankKey     = "workspace-blank-key"
	ReasonWorkspaceUnknownKey   = "workspace-unknown-key"
	ReasonWorkspaceFollowsEpic  = "workspace-follows-epic"
	ReasonWorkspaceNotJoinable  = "workspace-not-joinable"
	ReasonWorkspaceBadView      = "workspace-bad-view"
	ReasonWorkspaceNotStarrable = "workspace-not-starrable"
)

// Group-by values of a workspace view.
const (
	WorkspaceGroupNone    = "none"
	WorkspaceGroupProject = "project"
	WorkspaceGroupStatus  = "status"
)

// Sort values of a workspace view. The labels live in the web.
const (
	SortName     = "name"
	SortActivity = "activity"
)

// WorkspaceGroups is every Group value, in the order help and refusals name them.
var WorkspaceGroups = []string{WorkspaceGroupNone, WorkspaceGroupProject, WorkspaceGroupStatus}

// Sorts is every Sort value, in the order help and refusals name them.
var Sorts = []string{SortName, SortActivity}

// WorkspaceView is how the sidebar orders and groups one workspace.
// On-top rows float to the top of their own group; Needs you wins over Starred.
type WorkspaceView struct {
	NeedsYouOnTop bool   `json:"needs_you_on_top"`
	StarredOnTop  bool   `json:"starred_on_top"`
	Group         string `json:"group"`
	Sort          string `json:"sort"`
}

// DefaultWorkspaceView is what a workspace reads as until a view is saved.
var DefaultWorkspaceView = WorkspaceView{NeedsYouOnTop: true, Group: WorkspaceGroupNone, Sort: SortName}
