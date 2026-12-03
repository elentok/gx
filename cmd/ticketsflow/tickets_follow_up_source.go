package ticketsflow

import (
	"strings"

	"github.com/elentok/gx/cmd/agentsession"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/nativerunner/holder"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/ticketgit"
)

// callerSourceEpics is the epic a follow-up filed now comes from, as
// project:epic in a list of at most one, or nil for a filing from a plain chat
// or by a person, and for an epic that is not recordable.
func callerSourceEpics(d Deps) []string {
	ref := callerEpic(d)
	_, epic, ok := strings.Cut(ref, ":")
	if !ok || !candidates.RecordableSource(projectDir(d, ref), epic) {
		return nil
	}
	return []string{ref}
}

// projectDir is the directory of the project of the epic ref, or "" when it
// cannot be resolved.
func projectDir(d Deps, ref string) string {
	cwd, err := d.Cwd()
	if err != nil {
		return ""
	}
	dir, _, _, err := tickets.ResolveEpicTarget(d.dirs(), cwd, ref)
	if err != nil {
		return ""
	}
	return dir
}

// callerEpic is the project:epic the caller works on, or "". The calling
// agent's session ticket decides: a Retro stands for the epic it reviews, any
// other ticket for its own epic. Without a session ticket the iteration branch
// of the working folder decides.
func callerEpic(d Deps) string {
	if ref := sessionSourceEpic(d); ref != "" {
		return ref
	}
	cwd, err := d.Cwd()
	if err != nil {
		return ""
	}
	branch, err := git.CurrentBranch(cwd)
	if err != nil {
		return ""
	}
	epic, _, ok := ticketgit.ParseIterationBranch(branch)
	if !ok {
		return ""
	}
	root, err := tickets.RootForDirs(d.dirs(), cwd)
	if err != nil {
		return ""
	}
	return tickets.ProjectName(root) + ":" + epic
}

func sessionSourceEpic(d Deps) string {
	if d.Getenv == nil {
		return ""
	}
	id := d.Getenv(holder.AgentSessionEnv)
	if id == "" {
		return ""
	}
	read := d.ReadSession
	if read == nil {
		read = func(id string) (wire.SessionInfo, error) { return agentsession.ServerSession(d.dirs(), id) }
	}
	s, err := read(id)
	if err != nil || s.Ticket == "" {
		return ""
	}
	addr, err := tickets.ParseAddress(s.Ticket, tickets.AddressContext{})
	if err != nil {
		return ""
	}
	if addr.Epic == tickets.OneOffsEpic {
		return retroEpic(d, s.Ticket)
	}
	return addr.Project + ":" + addr.Epic
}

// retroEpic is the epic the one-off at addr reviews when it is a Retro, or ""
// for any other one-off.
func retroEpic(d Deps, addr string) string {
	cwd, err := d.Cwd()
	if err != nil {
		return ""
	}
	_, tk, err := ticketref.FindTicket(d.dirs(), cwd, addr)
	if err != nil {
		return ""
	}
	project, epic, ok := oneoff.ParseRetroKey(tk.Unique)
	if !ok {
		return ""
	}
	return project + ":" + epic
}
