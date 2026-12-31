package ops

import "time"

// The verdicts of a cleanup row.
const (
	CleanupVerdictSafe     = "safe"
	CleanupVerdictUnclear  = "unclear"
	CleanupVerdictYourCall = "your-call"
)

// The kinds of a cleanup row, and of its parts.
const (
	CleanupKindBranch   = "branch"
	CleanupKindWorktree = "worktree"
	// CleanupKindChat is a chat or a Design session; its part is named by the
	// session id.
	CleanupKindChat = "chat"
	// CleanupKindEpic is a finished epic, the unit Archive acts on; its own part
	// is named by the epic.
	CleanupKindEpic = "epic"
)

// CleanupPart is one thing a row can remove.
type CleanupPart struct {
	Kind string `json:"kind"`
	// Name is the branch name or the worktree path.
	Name string `json:"name"`
	// DisplayName is what the page shows in place of Name, where Name is not
	// readable.
	DisplayName string `json:"display_name,omitempty"`
	Ticked      bool   `json:"ticked,omitempty"`
	// Stays says why a part of a Safe row is left unticked.
	Stays string `json:"stays,omitempty"`
	// Untickable marks a part the person cannot select.
	Untickable bool `json:"untickable,omitempty"`
	// Token is the state the part was shown in: its commit and uncommitted files.
	Token string `json:"token"`
	// Lost names the work that only removing this part drops, such as
	// "2 commits"; empty when it loses nothing.
	Lost string `json:"lost,omitempty"`
}

// CleanupRow is one item of old work with the server's verdict on it.
type CleanupRow struct {
	ID      string `json:"id"`
	Project string `json:"project"`
	Kind    string `json:"kind"`
	// Name is the branch, the path of a worktree with no branch, or a chat's name.
	Name    string        `json:"name"`
	Verdict string        `json:"verdict"`
	Reason  string        `json:"reason"`
	Parts   []CleanupPart `json:"parts"`
	// QuietSince is when the work was last touched; zero when unknown.
	QuietSince time.Time `json:"quiet_since,omitzero"`
	// Untickable marks a row the person cannot select.
	Untickable bool `json:"untickable,omitempty"`
	// RetroAddress names the Retro that stops an epic row from being archived.
	RetroAddress string `json:"retro_address,omitempty"`
	// CanAddCodeReview marks a finished unmerged epic that has neither a pull
	// request nor a code-review ticket.
	CanAddCodeReview bool `json:"can_add_code_review,omitempty"`
	// Token is made from the tokens of Parts.
	Token string `json:"token"`
	// Advice is the advice recorded for the row's current Token.
	Advice *CleanupAdvice `json:"advice,omitempty"`
	// SizeBytes is a worktree row's disk size, set only by a read that asks for
	// sizes and only once measured.
	SizeBytes *uint64 `json:"size_bytes,omitempty"`
}

// The state of a project's stored scan. A rescan of a project that has a result
// keeps that result's state.
const (
	CleanupStateScanning = "scanning" // no result yet, so no rows
	CleanupStateDone     = "done"
	CleanupStateFailed   = "failed"
)

// CleanupProject names a project of the all-projects read. Error says why its
// scan failed; it then has no rows.
type CleanupProject struct {
	Project string `json:"project"`
	State   string `json:"state"`
	Error   string `json:"error,omitempty"`
	// AgentTicket is the live cleanup one-off of the project, or empty.
	AgentTicket string `json:"agent_ticket,omitempty"`
}

// CleanupScanStarted names the projects a "start a scan" write is scanning; each
// sends EventCleanupListChanged when it ends.
type CleanupScanStarted struct {
	Projects []string `json:"projects"`
}

// CleanupList is the cleanup read route's result with no project.
type CleanupList struct {
	Projects []CleanupProject `json:"projects"`
	Rows     []CleanupRow     `json:"rows"`
	// Job is the running clean job or the last one's result; nil when none.
	Job *CleanupJob `json:"job,omitempty"`
}
