package ops

import (
	"time"

	"github.com/elentok/gx/server/wire"
)

// Chat draft folder choices.
const (
	ChatDraftFolderSource   = "source"
	ChatDraftFolderTrunk    = "trunk"
	ChatDraftFolderWorktree = "worktree"
	// ChatDraftFolderDir launches in an existing folder of the project: its
	// root or one of its worktrees, named by the draft's Dir.
	ChatDraftFolderDir = "dir"
)

// ReasonChatDraftStartFailed: Start hit an error that is not a refusal; the draft stays.
const ReasonChatDraftStartFailed = "start-failed"

// ChatDraft is a brief and the launch settings of a chat that does not exist
// yet. Dir is the resolved folder for source, trunk and dir, empty for worktree
// until Start. Worktree names the new worktree; StartError is set when a Start
// failed.
type ChatDraft struct {
	ID      string `json:"id"`
	Project string `json:"project"`
	Name    string `json:"name"`
	Harness string `json:"harness"`
	Model   string `json:"model"`
	Effort  string `json:"effort"`
	Brief   string `json:"brief"`
	Folder  string `json:"folder"`
	Dir     string `json:"dir"`
	// SourceDir is the folder of the chat the draft was made from, kept so a
	// folder edit back to "source" finds it again. Empty when there is no source chat.
	SourceDir  string    `json:"source_dir"`
	Worktree   string    `json:"worktree"`
	StartError string    `json:"start_error"`
	Revision   int       `json:"revision"`
	EditedAt   time.Time `json:"edited_at"`
	// Images lists the image and file ids, in attach order; the server alone
	// writes it (upload and delete routes).
	Images []string `json:"images"`
	// Files describes the file ids of Images, computed on read (never stored).
	Files []wire.PromptFile `json:"files"`
	// Label is computed by the server on every read (never stored).
	Label string `json:"label"`
}

// ChatDraftCreateRequest creates a chat draft. FromSession names the session
// whose workspace and folder the draft starts from. Workspace names the
// workspace of a draft with no FromSession; the brief may be empty.
type ChatDraftCreateRequest struct {
	Project     string `json:"project"`
	Brief       string `json:"brief"`
	Name        string `json:"name"`
	Harness     string `json:"harness"`
	Model       string `json:"model"`
	Effort      string `json:"effort"`
	Folder      string `json:"folder"`
	Worktree    string `json:"worktree"`
	FromSession string `json:"from_session"`
	Workspace   string `json:"workspace,omitempty"`
}

// ChatDraftReadRequest names one draft on the read and delete routes.
type ChatDraftReadRequest struct {
	ID string `json:"id"`
}

// ChatDraftSaveRequest saves a draft against the revision the caller saw. The
// brief is always written; a settings field left out (nil) stays as it is.
type ChatDraftSaveRequest struct {
	ID       string  `json:"id"`
	Brief    string  `json:"brief"`
	Revision int     `json:"revision"`
	Project  *string `json:"project,omitempty"`
	Name     *string `json:"name,omitempty"`
	Harness  *string `json:"harness,omitempty"`
	Model    *string `json:"model,omitempty"`
	Effort   *string `json:"effort,omitempty"`
	Folder   *string `json:"folder,omitempty"`
	Worktree *string `json:"worktree,omitempty"`
	// Dir names the folder of the "dir" choice; the other choices resolve it.
	Dir *string `json:"dir,omitempty"`
}

// Settings reports whether the save changes anything besides the brief.
func (r ChatDraftSaveRequest) Settings() bool { return r.Edit().Settings() }

// ChatDraftEdit is the brief and settings of a save without the id and the
// revision: what Start applies to the draft before it runs. A settings field
// left out (nil) stays as it is.
type ChatDraftEdit struct {
	Brief    string  `json:"brief"`
	Project  *string `json:"project,omitempty"`
	Name     *string `json:"name,omitempty"`
	Harness  *string `json:"harness,omitempty"`
	Model    *string `json:"model,omitempty"`
	Effort   *string `json:"effort,omitempty"`
	Folder   *string `json:"folder,omitempty"`
	Worktree *string `json:"worktree,omitempty"`
	// Dir names the folder of the "dir" choice; the other choices resolve it.
	Dir *string `json:"dir,omitempty"`
}

// Settings reports whether the edit changes anything besides the brief.
func (e ChatDraftEdit) Settings() bool {
	return e.Project != nil || e.Name != nil || e.Harness != nil || e.Model != nil ||
		e.Effort != nil || e.Folder != nil || e.Worktree != nil || e.Dir != nil
}

// Edit is the save without its id and revision.
func (r ChatDraftSaveRequest) Edit() ChatDraftEdit {
	return ChatDraftEdit{Brief: r.Brief, Project: r.Project, Name: r.Name, Harness: r.Harness,
		Model: r.Model, Effort: r.Effort, Folder: r.Folder, Worktree: r.Worktree, Dir: r.Dir}
}

// ChatDraftStartRequest starts a draft. A non-nil Edit is applied under the
// draft's lock first, with no revision check.
type ChatDraftStartRequest struct {
	ID   string         `json:"id"`
	Edit *ChatDraftEdit `json:"edit,omitempty"`
}

// ChatDraftResult answers every chat draft route. A refusal is a result:
// Reason is a wire.Reason* or a ReasonDraft* constant. Started is the session
// id a gone draft became, when a Start record exists. Deleted: a delete
// removed the draft.
type ChatDraftResult struct {
	Refused bool       `json:"refused,omitempty"`
	Reason  string     `json:"reason,omitempty"`
	Message string     `json:"message,omitempty"`
	Deleted bool       `json:"deleted,omitempty"`
	Draft   *ChatDraft `json:"draft,omitempty"`
	Started string     `json:"started,omitempty"`
}

func (r ChatDraftResult) Refusal() (bool, string, string) { return r.Refused, r.Reason, r.Message }

// WithRefusal is a refused result with reason, for callers that never reached the server.
func (ChatDraftResult) WithRefusal(reason string) ChatDraftResult {
	return ChatDraftResult{Refused: true, Reason: reason}
}
