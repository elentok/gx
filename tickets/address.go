package tickets

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Reason codes carried by AddressError. They are the stable, machine-readable
// part of a refusal; the message is for humans and may change.
const (
	CodeMalformedAddress  = "malformed-address"
	CodeEpicRequired      = "epic-required"
	CodeUnknownProject    = "unknown-project"
	CodeUnknownEpic       = "unknown-epic"
	CodeUnknownTicket     = "unknown-ticket"
	CodeAmbiguousOriginal = "ambiguous-original" // several archived tickets claim one old address
	CodeCategoryRequired  = "category-required"
	CodeCategoryConflict  = "category-conflict"
	CodeNotFollowUpsEpic  = "not-follow-ups-epic"
	CodeSectionRequired   = "section-required"
	CodeStatusOverride    = "status-override"
	CodeTypeOverride      = "type-override"
	CodeDuplicateFollowUp = "duplicate-follow-up"   // `follow-up add` of a title an open follow-up has (--force files it anyway)
	CodeEpicJSON          = "epic-json-unsupported" // `tickets show --json` on an epic
	CodeDuplicateTicket   = "duplicate-ticket"      // `tickets add` of a title a live sibling under the same parent has

	// `tickets move` refusals.
	CodeMoveStatus       = "move-status"
	CodeMoveRunHistory   = "move-run-history"
	CodeMoveLineage      = "move-lineage"
	CodeMoveMapSource    = "move-map-source"
	CodeMoveSameEpic     = "move-same-epic"
	CodeMoveCrossProject = "move-cross-project"
	CodeMoveBrokenProj   = "move-broken-project"
	CodeMoveActive       = "move-active" // queued or live on the server

	// `tickets close` refusals (a ticket outside follow-ups is
	// CodeNotFollowUpsEpic).
	CodeCloseStatus     = "close-status"
	CodeCloseReason     = "close-reason"
	CodeCloseNoteNeeded = "close-note-required"

	// CodeServerStamped refuses a write to an epic field only the server stamps.
	CodeServerStamped = "server-stamped"

	// CodeOneOffFinished refuses a write to an aged-out one-off.
	CodeOneOffFinished = "one-off-finished"

	// CodeOldAddress refuses a write that followed an old address, or that
	// targets an archived epic.
	CodeOldAddress = "old-address"
)

// AddressError is a refused address with a stable Code.
type AddressError struct {
	Code string
	Msg  string
}

func (e *AddressError) Error() string { return e.Code + ": " + e.Msg }

// Address is the one canonical name of a ticket: "project:epic/06".
type Address struct {
	Project string
	Epic    string
	ID      string
}

func (a Address) String() string { return a.Project + ":" + a.Epic + "/" + a.ID }

// AddressContext supplies what short forms omit: the cwd project, and the
// current epic (empty when cwd is not inside one).
type AddressContext struct {
	Project string
	Epic    string
}

// AddressOfPath names the ticket with the given id stored at path, when path
// sits in the tracker's <project>/<epic>/issues/<file>.md layout, or in the
// aged-out layout of AgedOutPath, which names the source epic. Ad-hoc files
// outside both have no address.
func AddressOfPath(path, id string) (Address, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return Address{}, false
	}
	issuesDir := filepath.Dir(abs)
	if filepath.Base(issuesDir) != "issues" {
		return Address{}, false
	}
	epicDir := filepath.Dir(issuesDir)
	projectDir := filepath.Dir(epicDir)
	if agedRoot := filepath.Dir(projectDir); filepath.Base(agedRoot) == agedOutDir {
		projectDir = filepath.Dir(agedRoot)
	}
	return Address{Project: ProjectName(projectDir), Epic: filepath.Base(epicDir), ID: id}, true
}

// SplitTrailerValue is the inverse of Address.String for a commit trailer
// value, tolerating the legacy "epic/id" form that carries no project.
func SplitTrailerValue(v string) (epic, id string, ok bool) {
	if i := strings.IndexByte(v, ':'); i >= 0 {
		v = v[i+1:]
	}
	i := strings.LastIndexByte(v, '/')
	if i < 0 {
		return "", "", false
	}
	return v[:i], v[i+1:], true
}

var addressRe = regexp.MustCompile(`^(?:(?:([^:/\s]+):)?([^:/\s]+)/)?(\d+[[:alpha:]]?\d*)$`)

// ParseAddress accepts "project:epic/06", "epic/06" and "06" and always
// returns the full form. Short forms are an input convenience only: nothing
// stores or prints them.
func ParseAddress(s string, ctx AddressContext) (Address, error) {
	m := addressRe.FindStringSubmatch(s)
	if m == nil {
		return Address{}, &AddressError{CodeMalformedAddress, fmt.Sprintf("%q is not a ticket address (want project:epic/06, epic/06 or 06)", s)}
	}
	project, epic, id := m[1], m[2], m[3]
	if project == "" {
		project = ctx.Project
	}
	if epic == "" {
		epic = ctx.Epic
	}
	// Both name directories, so neither may climb out of its parent.
	for _, part := range []string{project, epic} {
		if part == "." || part == ".." {
			return Address{}, &AddressError{CodeMalformedAddress, fmt.Sprintf("%q is not a ticket address: %q is not a project or epic name", s, part)}
		}
	}
	if epic == "" {
		return Address{}, &AddressError{CodeEpicRequired, fmt.Sprintf("%q names no epic and the current directory is not inside one", s)}
	}
	return Address{Project: project, Epic: epic, ID: PadID(id)}, nil
}

var epicAddressRe = regexp.MustCompile(`^([^:/\s]+):([^:/\s]+)$`)

// ParseEpicAddress splits "project:epic", the address of an epic itself (a
// ticket address has a trailing /id).
func ParseEpicAddress(s string) (project, epic string, ok bool) {
	m := epicAddressRe.FindStringSubmatch(s)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// ParseQueuedAddress parses a queue entry: a ticket address, or an epic address
// ("project:epic"), which comes back with an empty ID.
func ParseQueuedAddress(s string) (Address, error) {
	if project, epic, ok := ParseEpicAddress(s); ok {
		return Address{Project: project, Epic: epic}, nil
	}
	return ParseAddress(s, AddressContext{})
}

// EpicTicketMDPath is the ticket.md of the epic called name under projectDir,
// or CodeUnknownEpic when there is none.
func EpicTicketMDPath(projectDir, project, name string) (string, error) {
	path := filepath.Join(projectDir, name, "ticket.md")
	// The loader skips dot-dirs, so they are never epics; refusing them also
	// keeps ".." from escaping projectDir.
	unknown := &AddressError{Code: CodeUnknownEpic, Msg: fmt.Sprintf("no epic %q in project %q", name, project)}
	if strings.HasPrefix(name, ".") {
		return "", unknown
	}
	if _, err := os.Stat(path); err != nil {
		return "", unknown
	}
	return path, nil
}

// PadID zero-pads a ticket id to the two digits ids are stored with ("6a" is
// "06a"). The id must start with a digit.
func PadID(id string) string {
	if len(id) == 1 || id[1] < '0' || id[1] > '9' {
		return "0" + id
	}
	return id
}
