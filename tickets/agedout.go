package tickets

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// agedOutDir is the folder under a project dir holding aged-out one-offs. The
// dot prefix keeps Load, and so the index, from reading it.
const agedOutDir = ".aged-out"

const agedOutMonth = "2006-01"

// AgedOutPath is where an aged-out one-off lives: filed by its month of
// creation, then by the epic it left (OneOffsEpic or ArchivedOneOffsEpic),
// since both can hold the same ticket id.
func AgedOutPath(projectDir string, created time.Time, source, filename string) string {
	return filepath.Join(agedOutIssuesDir(projectDir, created.UTC().Format(agedOutMonth), source), filename)
}

func agedOutIssuesDir(projectDir, month, source string) string {
	return filepath.Join(projectDir, agedOutDir, month, source, "issues")
}

// IsAgedOutPath reports whether path is the aged-out folder or lies under it.
func IsAgedOutPath(path string) bool {
	return slices.Contains(strings.Split(filepath.ToSlash(path), "/"), agedOutDir)
}

// AgedOutRefusal refuses a write to the aged-out one-off the caller named name.
func AgedOutRefusal(name string) *AddressError {
	return &AddressError{Code: CodeOneOffFinished, Msg: name + " is a finished one-off; it is read-only"}
}

// RefuseAgedOut is the AgedOutRefusal of addr when it leads to an aged-out
// one-off of projectDir, else nil. A load or lookup failure is nil too: the
// caller's own lookup reports it.
func RefuseAgedOut(projectDir string, addr Address) *AddressError {
	epics, err := Load(projectDir)
	if err != nil {
		return nil
	}
	at, err := Locate(addr.Project, projectDir, epics, addr)
	if err != nil || !at.AgedOut {
		return nil
	}
	return AgedOutRefusal(addr.String())
}

// AgedOutTicket is an aged-out one-off with the epic it left and its month of
// creation.
type AgedOutTicket struct {
	Ticket Ticket
	Source string
	Month  string
}

// ListAgedOut lists the project's aged-out one-offs, oldest month first. No
// graph checks run on them: a parent and its child may sit in different months.
func ListAgedOut(projectDir string) ([]AgedOutTicket, error) {
	months, err := os.ReadDir(filepath.Join(projectDir, agedOutDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []AgedOutTicket
	for _, month := range months {
		if !month.IsDir() {
			continue
		}
		for _, source := range []string{OneOffsEpic, ArchivedOneOffsEpic} {
			loaded, err := loadIssueFiles(agedOutIssuesDir(projectDir, month.Name(), source), false)
			if err != nil && !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
			for _, t := range loaded {
				out = append(out, AgedOutTicket{Ticket: t, Source: source, Month: month.Name()})
			}
		}
	}
	return out, nil
}

// AgedOutEpics is the project's aged-out one-offs as one epic per source epic,
// across months, named like the source. It has no Path, HasTicketMD or map
// kind, so nothing writes an epic file for it.
func AgedOutEpics(projectDir string) ([]Epic, error) {
	all, err := ListAgedOut(projectDir)
	var out []Epic
	for _, source := range []string{OneOffsEpic, ArchivedOneOffsEpic} {
		epic := Epic{Name: source}
		for _, a := range all {
			if a.Source == source {
				epic.Tickets = append(epic.Tickets, a.Ticket)
			}
		}
		if len(epic.Tickets) > 0 {
			out = append(out, epic)
		}
	}
	return out, err
}

// FindAgedOut returns every aged-out one-off whose current address is ticket id
// of the source epic.
func FindAgedOut(projectDir, source, id string) ([]AgedOutTicket, error) {
	all, err := ListAgedOut(projectDir)
	return withAddress(all, source, id), err
}

// FindAgedOutOriginal returns every aged-out one-off first created under addr.
// A caller that needs one answers CodeAmbiguousOriginal for several.
func FindAgedOutOriginal(projectDir string, addr Address) ([]AgedOutTicket, error) {
	all, err := ListAgedOut(projectDir)
	return withOriginal(all, addr), err
}

func withAddress(all []AgedOutTicket, source, id string) []AgedOutTicket {
	return slices.DeleteFunc(slices.Clone(all), func(a AgedOutTicket) bool {
		return a.Source != source || ticketKey(a.Ticket) != SiblingKey(id)
	})
}

func withOriginal(all []AgedOutTicket, addr Address) []AgedOutTicket {
	return slices.DeleteFunc(slices.Clone(all), func(a AgedOutTicket) bool { return !IsOriginal(a.Ticket, addr) })
}

// agedOutBlocker is the aged-out one-off that a blocker on ticket id of epic
// names, by its current address or as the only one first created under it. An
// unreadable folder finds nothing, so the blocker stays blocking. An empty
// projectDir (a hand-built epic) has no folder to ask.
func agedOutBlocker(projectDir, epic, id string) (AgedOutTicket, bool) {
	if projectDir == "" || epic != OneOffsEpic && epic != ArchivedOneOffsEpic {
		return AgedOutTicket{}, false
	}
	all, err := ListAgedOut(projectDir)
	if err != nil {
		return AgedOutTicket{}, false
	}
	if found := withAddress(all, epic, id); len(found) > 0 {
		return found[0], true
	}
	if found := withOriginal(all, Address{Project: ProjectName(projectDir), Epic: epic, ID: id}); len(found) == 1 {
		return found[0], true
	}
	return AgedOutTicket{}, false
}

// agedEpic is the source epic with its aged-out tickets added to the live ones.
// The source folder may be gone, which leaves only the aged-out tickets.
func agedEpic(projectDir string, epics []Epic, aged []AgedOutTicket, source string) Epic {
	e := Epic{Name: source, Path: filepath.Join(projectDir, source)}
	if i := slices.IndexFunc(epics, func(l Epic) bool { return l.Name == source }); i >= 0 {
		e = epics[i]
	}
	e.Tickets = slices.Clone(e.Tickets)
	for _, a := range aged {
		if a.Source == source {
			e.Tickets = append(e.Tickets, a.Ticket)
		}
	}
	e.cache = &epicCache{}
	// Aged-out files skip the loader's checks, and the blocker walk needs an
	// acyclic parent graph.
	e.quarantineInvalidParents()
	return e
}

// projectDir is the project folder holding e, empty for a hand-built epic.
func (e Epic) projectDir() string {
	if e.Path == "" {
		return ""
	}
	return filepath.Dir(e.Path)
}

// AgedOutBlocker is the aged-out one-off of e's project that ref, a blocked_by
// token written in e, names.
func (e Epic) AgedOutBlocker(ref string) (AgedOutTicket, bool) {
	dir := e.projectDir()
	epic, id := e.Name, ref
	if strings.Contains(ref, "/") {
		project := ProjectName(dir)
		a, err := ParseAddress(ref, AddressContext{Project: project})
		if err != nil || a.Project != project {
			return AgedOutTicket{}, false
		}
		epic, id = a.Epic, a.ID
	}
	return agedOutBlocker(dir, epic, id)
}
