// Package ticketref resolves the ticket, epic and project a command names:
// addresses, file paths and bare epic names.
package ticketref

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketgit"
	"github.com/elentok/gx/tickets/ticketlog"
)

// FindTicket is Locate for a caller that wants the ticket alone, under its
// current address. On an error the address is the asked one.
func FindTicket(dirs config.Dirs, cwd, addr string) (tickets.Address, tickets.Ticket, error) {
	a, at, err := Locate(dirs, cwd, addr)
	if err != nil {
		return a, tickets.Ticket{}, err
	}
	return at.Addr, at.Ticket, nil
}

// FindWriteTicket is FindTicket for a command that writes the ticket: it
// refuses an address that only reads may follow.
func FindWriteTicket(dirs config.Dirs, cwd, addr string) (tickets.Address, tickets.Ticket, error) {
	a, at, err := Locate(dirs, cwd, addr)
	if err != nil {
		return a, tickets.Ticket{}, err
	}
	if refusal := at.FollowedRefusal(a); refusal != nil {
		return a, tickets.Ticket{}, refusal
	}
	return at.Addr, at.Ticket, nil
}

// Locate resolves addr (full or short form) against the cwd project, returning
// the asked address and where it led. An address that names nothing is refused
// with a tickets.AddressError carrying a stable code.
func Locate(dirs config.Dirs, cwd, addr string) (tickets.Address, tickets.Location, error) {
	var none tickets.Location
	ctx, rootErr := addressContext(dirs, cwd)
	a, err := tickets.ParseAddress(addr, ctx)
	if err != nil {
		return a, none, err
	}
	if a.Project == "" {
		// A short form needs the cwd project, which cwd doesn't have.
		return a, none, rootErr
	}
	root, err := ProjectRoot(dirs, cwd, a.Project)
	if err != nil {
		return a, none, err
	}

	epics, err := tickets.LoadResolved(a.Project, root)
	if err != nil {
		return a, none, err
	}
	at, err := tickets.Locate(a.Project, root, epics, a)
	var ae *tickets.AddressError
	if !errors.As(err, &ae) || ae.Code != tickets.CodeUnknownTicket {
		return a, at, err
	}
	if slices.ContainsFunc(epics, func(e tickets.Epic) bool { return e.Name == a.Epic }) {
		return a, none, &tickets.AddressError{Code: tickets.CodeUnknownTicket, Msg: fmt.Sprintf("no ticket %s in epic %q", a.ID, a.Epic)}
	}
	return a, none, &tickets.AddressError{Code: tickets.CodeUnknownEpic, Msg: fmt.Sprintf("no epic %q in project %q", a.Epic, a.Project)}
}

// addressContext is what cwd fills into a short address. The error says why it
// has no project.
func addressContext(dirs config.Dirs, cwd string) (tickets.AddressContext, error) {
	ctx := tickets.AddressContext{Epic: CurrentEpic(cwd)}
	root, err := tickets.RootForDirs(dirs, cwd)
	if err == nil {
		ctx.Project = tickets.ProjectName(root)
	}
	return ctx, err
}

// FullAddress completes a short address from the caller's folder, for a verb
// that sends it to the server, which cannot know that folder. It does not look
// the ticket up. Anything that is no address here comes back unchanged, so the
// server's own refusal answers it.
func FullAddress(env cmdbase.Env, addr string) (string, error) {
	if a, err := tickets.ParseAddress(addr, tickets.AddressContext{}); err == nil && a.Project != "" {
		return addr, nil
	}
	cwd, err := env.Cwd()
	if err != nil {
		return "", err
	}
	ctx, rootErr := addressContext(env.Dirs(), cwd)
	a, err := tickets.ParseAddress(addr, ctx)
	if err != nil {
		return addr, nil
	}
	if a.Project == "" {
		return "", rootErr
	}
	return a.String(), nil
}

// ProjectRoot is the one resolver for a `project:` address prefix: the ticket
// store directory of the registered project called project, which may be the
// cwd project or any other. An unregistered name is refused with
// tickets.CodeUnknownProject. add, show, set and section use it; close and
// move are meant to reuse it.
func ProjectRoot(dirs config.Dirs, cwd, project string) (string, error) {
	if root, err := tickets.RootForDirs(dirs, cwd); err == nil && tickets.ProjectName(root) == project {
		return root, nil
	}
	cfg, err := dirs.Load()
	if err != nil {
		return "", err
	}
	return tickets.ProjectDirByName(cfg.TicketStore.Path, project)
}

// ResolveProject is ProjectRoot for a command with an optional project
// argument: an empty one means the cwd's project. It returns the name too.
func ResolveProject(env cmdbase.Env, project string) (root, name string, err error) {
	cwd, err := env.Getwd()
	if err != nil {
		return "", "", err
	}
	if project == "" {
		cwdRoot, err := tickets.RootForDirs(env.Dirs(), cwd)
		if err != nil {
			return "", "", err
		}
		project = tickets.ProjectName(cwdRoot)
	}
	root, err = ProjectRoot(env.Dirs(), cwd, project)
	return root, project, err
}

// ParseEpicArg accepts "project:epic", or a bare epic slug, which leaves
// project empty for the cwd project to fill in.
func ParseEpicArg(s string) (project, epic string, ok bool) {
	if project, epic, ok := tickets.ParseEpicAddress(s); ok {
		return project, epic, true
	}
	if s == "" || strings.ContainsAny(s, ":/ \t\n") {
		return "", "", false
	}
	return "", s, true
}

// ResolveEpic finds the ticket root, project and ticket.md for an epic
// argument whose project may be empty (the cwd project), and checks the epic
// exists.
func ResolveEpic(dirs config.Dirs, cwd, project, name string) (root, resolved, path string, err error) {
	root, project, err = epicProject(dirs, cwd, project)
	if err != nil {
		return "", "", "", err
	}
	path, err = tickets.EpicTicketMDPath(root, project, name)
	if err != nil {
		return "", "", "", err
	}
	return root, project, path, nil
}

// ResolveShownEpic is ResolveEpic for a reader: an epic under .archive answers
// too, with that folder as its root.
func ResolveShownEpic(dirs config.Dirs, cwd, project, name string) (root, resolved, path string, err error) {
	root, project, err = epicProject(dirs, cwd, project)
	if err != nil {
		return "", "", "", err
	}
	path, err = tickets.EpicTicketMDPath(root, project, name)
	if err == nil {
		return root, project, path, nil
	}
	archive := tickets.ArchiveDir(root)
	if archived, archiveErr := tickets.EpicTicketMDPath(archive, project, name); archiveErr == nil {
		return archive, project, archived, nil
	}
	return "", "", "", err
}

// LoadShownEpics loads the epics of a root ResolveShownEpic returned.
func LoadShownEpics(project, root string) ([]tickets.Epic, error) {
	if !isArchiveDir(root) {
		return tickets.Load(root)
	}
	projectDir := filepath.Dir(root)
	live, err := tickets.Load(projectDir)
	if err != nil {
		return nil, err
	}
	return tickets.LoadArchivedResolved(project, projectDir, live)
}

func isArchiveDir(dir string) bool {
	return filepath.Base(dir) == filepath.Base(tickets.ArchiveDir(""))
}

func epicProject(dirs config.Dirs, cwd, project string) (root, resolved string, err error) {
	if project != "" {
		root, err = ProjectRoot(dirs, cwd, project)
		return root, project, err
	}
	root, err = tickets.RootForDirs(dirs, cwd)
	return root, tickets.ProjectName(root), err
}

// ResolveTicketRef turns a command's ticket argument — a file path, a ticket or
// epic address, or a bare epic slug — into the ticket file's path. An existing
// regular file always wins, so a path never gets reinterpreted; a directory
// does not, as a worktree folder may share an epic's name. Anything else, and a
// ".md" name, is passed through for the caller's own "no such file" error.
func ResolveTicketRef(dirs config.Dirs, getwd func() (string, error), arg string) (string, error) {
	return resolveRef(dirs, getwd, arg, FindTicket)
}

// resolveRef is ResolveTicketRef with find looking up a ticket address.
func resolveRef(dirs config.Dirs, getwd func() (string, error), arg string,
	find func(config.Dirs, string, string) (tickets.Address, tickets.Ticket, error),
) (string, error) {
	if info, err := os.Stat(arg); (err == nil && info.Mode().IsRegular()) || getwd == nil {
		return arg, nil
	}
	cwd, err := getwd()
	if err != nil {
		return "", err
	}
	if project, epic, ok := tickets.ParseEpicAddress(arg); ok {
		_, _, path, err := ResolveShownEpic(dirs, cwd, project, epic)
		return path, err
	}
	_, t, err := find(dirs, cwd, arg)
	var addrErr *tickets.AddressError
	if errors.As(err, &addrErr) && addrErr.Code == tickets.CodeMalformedAddress {
		if _, slug, ok := ParseEpicArg(arg); ok && !strings.HasSuffix(arg, ".md") {
			_, _, path, err := ResolveShownEpic(dirs, cwd, "", slug)
			return path, err
		}
		return arg, nil
	}
	if err != nil {
		return "", err
	}
	return t.Path, nil
}

// ResolveWriteRef is ResolveTicketRef for a command that writes the file: it
// refuses an aged-out one-off, an archived epic and a followed old address. A
// file path the caller typed passes the last two.
func ResolveWriteRef(dirs config.Dirs, getwd func() (string, error), arg string) (string, error) {
	path, err := resolveRef(dirs, getwd, arg, FindWriteTicket)
	if err != nil {
		return "", err
	}
	if path != arg && IsEpicTicketMD(path) && isArchiveDir(filepath.Dir(filepath.Dir(path))) {
		return "", tickets.ArchivedEpicRefusal(arg)
	}
	if isAgedOut(path) {
		return "", tickets.AgedOutRefusal(arg)
	}
	return path, nil
}

// isAgedOut is tickets.IsAgedOutPath for a path that may be relative, such as a
// bare filename typed inside the aged-out folder.
func isAgedOut(path string) bool {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	return tickets.IsAgedOutPath(abs)
}

// IsEpicTicketMD reports whether path is an epic's own ticket.md, the file a
// project:epic address resolves to.
func IsEpicTicketMD(path string) bool {
	return filepath.Base(path) == "ticket.md"
}

// TicketLabel is how output names the ticket at path: its canonical address
// when path sits in the tracker's <project>/<epic>/issues/<file>.md layout,
// the path itself for anything else (ad-hoc files have no address). An epic's
// ticket.md is labelled by the epic's own address, project:epic.
func TicketLabel(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	if IsEpicTicketMD(abs) {
		epicDir := filepath.Dir(abs)
		return tickets.ProjectName(filepath.Dir(epicDir)) + ":" + filepath.Base(epicDir)
	}
	t, err := schema.ParseTicket(abs)
	if err != nil {
		return path
	}
	a, ok := tickets.AddressOfPath(abs, string(t.ID))
	if !ok {
		return path
	}
	return a.String()
}

// ArchivedLabel is the address, project:epic or project:epic/ID, of the epic
// ticket.md or issue file at path when its epic sits in the project's archive.
func ArchivedLabel(path string) (string, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	epicDir, id := filepath.Dir(abs), ""
	if !IsEpicTicketMD(abs) {
		issues := filepath.Dir(abs)
		if filepath.Base(issues) != "issues" {
			return "", false
		}
		var ok bool
		if _, id, _, ok = tickets.ParseTicketFilename(filepath.Base(abs)); !ok {
			return "", false
		}
		epicDir = filepath.Dir(issues)
	}
	archive := filepath.Dir(epicDir)
	if !isArchiveDir(archive) {
		return "", false
	}
	label := tickets.ProjectName(filepath.Dir(archive)) + ":" + filepath.Base(epicDir)
	if id != "" {
		label += "/" + id
	}
	return label, true
}

// CurrentEpic is the epic cwd's worktree is working on, read from its
// iteration branch name; "" on any other branch.
func CurrentEpic(cwd string) string {
	branch, err := git.CurrentBranch(cwd)
	if err != nil {
		return ""
	}
	epic, _, _ := ticketgit.ParseIterationBranch(branch)
	return epic
}

// ResolveEpicArg resolves a command's single epic argument to an epic path. A
// `project:epic` address resolves against that project, as `gx tickets show`
// does. Otherwise arg is tried as a bare epic name against the current repo's
// ticket-store root (`gx tickets root`); if that directory doesn't exist, arg
// is returned unchanged so a full path still works.
func ResolveEpicArg(dirs config.Dirs, arg, cwd string) string {
	if project, epic, ok := tickets.ParseEpicAddress(arg); ok {
		if root, err := ProjectRoot(dirs, cwd, project); err == nil {
			return filepath.Join(root, epic)
		}
		return arg
	}
	root, err := tickets.RootForDirs(dirs, cwd)
	if err != nil {
		return arg
	}
	candidate := filepath.Join(root, arg)
	if info, err := os.Stat(candidate); err == nil && info.IsDir() {
		return candidate
	}
	return arg
}

// LogReader reads the log of the ticket at an address, as seen from cwd.
func LogReader(dirs config.Dirs, cwd string) func(addr string) ([]ticketlog.LogEvent, error) {
	return func(addr string) ([]ticketlog.LogEvent, error) {
		_, t, err := FindTicket(dirs, cwd, addr)
		if err != nil {
			return nil, err
		}
		return ticketlog.ReadLog(t.Path)
	}
}
