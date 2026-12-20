package rebasenote

import (
	"strings"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

// facts is what a rebased ticket's agent must know, resumed or not.
func facts(l Launch) string {
	var b strings.Builder
	b.WriteString("The branch was rebased onto the new main (" + l.Note.NewBase + ").")
	if l.WipUndone {
		b.WriteString(" The WIP commit was undone: your earlier edits are uncommitted in the worktree.")
	}
	if len(l.Note.Files) > 0 {
		b.WriteString("\nFiles changed by the rebase:\n- " + strings.Join(l.Note.Files, "\n- "))
	}
	return b.String()
}

// ResumePrompt is the user turn sent to a resumed session after a rebase.
func ResumePrompt(l Launch) string {
	return facts(l) + "\n\nRe-read those files before you edit them again. " +
		"When your work is done, commit it with `git add -A` and a commit."
}

// FreshNote is the launch-note text for an agent with no session to resume.
func FreshNote(l Launch, t tickets.Ticket) string {
	if t.Type == string(schema.TypeCIFix) {
		return "Uncommitted edits in the worktree are your own, from the earlier CI-fix run. Keep them."
	}
	if l.Note == nil {
		if l.WipUndone {
			return "Uncommitted edits in the worktree are your own, from your earlier run. " +
				"Keep them and commit your work with `git add -A` and a commit."
		}
		return ""
	}
	return facts(l) + "\n\nEarlier uncommitted edits are in the worktree; keep them. " +
		"Re-read the changed files before you edit them. Commit your work with `git add -A` and a commit."
}

// Texts is the launch note and, when resuming, the user-turn prompt. The note
// rides along on a resume too: a failed resume falls back to it.
func (l Launch) Texts(t tickets.Ticket, resuming bool) (note, resume string) {
	if resuming && l.Note != nil {
		resume = ResumePrompt(l)
	}
	return FreshNote(l, t), resume
}

// Session is the session recorded at the stop of a ticket stopped for a
// rebase, "" when it was not stopped or has none. A ci-fix agent always starts cold.
func Session(storeDir string, a tickets.Address, t tickets.Ticket) string {
	if t.Type == string(schema.TypeCIFix) {
		return ""
	}
	if !HasStopped(storeDir, a) {
		return ""
	}
	st, err := schema.ParseTicket(t.Path)
	if err != nil || len(st.SessionIDs) == 0 {
		return ""
	}
	return st.SessionIDs[len(st.SessionIDs)-1]
}
