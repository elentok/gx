package ops

// WorktreeAddRequest is the body of POST /v1/worktrees/add behind `gx worktrees
// add`. Name is used as given for both the folder and the branch.
type WorktreeAddRequest struct {
	Project string `json:"project"`
	Name    string `json:"name"`
}

// WorktreeAddResult is the payload of POST /v1/worktrees/add: the new folder's
// path, or a refusal. A taken name refuses with wire.ReasonSessionWorktreeExists.
type WorktreeAddResult struct {
	Path    string `json:"path,omitempty"`
	Refused bool   `json:"refused,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// Refusal and Refuse let the CLI run the result through the shared web-call runner.
func (r WorktreeAddResult) Refusal() (bool, string, string) { return r.Refused, r.Reason, r.Message }
func (WorktreeAddResult) Refuse(reason, message string) WorktreeAddResult {
	return WorktreeAddResult{Refused: true, Reason: reason, Message: message}
}
