package tickets

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
)

// ticketShowJSON is the --json shape of `gx tickets show`.
type ticketShowJSON struct {
	Address   string   `json:"address"`
	Title     string   `json:"title"`
	Type      string   `json:"type"`
	Status    string   `json:"status"`
	Parent    *string  `json:"parent"`
	Agent     string   `json:"agent,omitempty"`
	BlockedBy []string `json:"blocked_by"`
	Path      string   `json:"path"`
	Body      string   `json:"body"`
}

// showOptions are the flags of `gx tickets show`.
type showOptions struct {
	JSON    bool
	Brief   bool
	Section string
	Tickets string
	// Exists prints nothing and reports through the exit code whether Section is present.
	Exists bool
}

// runTicketsShow resolves addr (full or short form) against the cwd project
// and prints the ticket. Short forms are expanded before anything is
// printed; an address that names nothing is refused with an
// tickets.AddressError carrying a stable code.
//
// With a non-empty section it prints only that "## section" of the ticket, or
// of every ticket of an epic that has it, each under a line naming the ticket.
// A single ticket without the section is an error; --section and --json are
// kept apart by the command's flag definitions.
func runTicketsShow(dirs config.Dirs, cwd, addr string, opts showOptions, w io.Writer) error {
	if opts.Exists {
		if opts.Section == "" || opts.JSON || opts.Brief {
			return errors.New("--exists needs --section and cannot be combined with --json or --brief")
		}
		var out bytes.Buffer
		if err := showSections(dirs, cwd, addr, opts, &out); err != nil {
			return err
		}
		if out.Len() == 0 {
			return &cmdbase.ExitError{Code: 1}
		}
		return nil
	}
	return showSections(dirs, cwd, addr, opts, w)
}

func showSections(dirs config.Dirs, cwd, addr string, opts showOptions, w io.Writer) error {
	jsonOut, brief, section := opts.JSON, opts.Brief, opts.Section
	filter, err := parseTicketFilter(opts.Tickets)
	if err != nil {
		return err
	}
	if filter != nil && section == "" {
		return errors.New("--tickets needs --section")
	}
	a, t, err := ticketref.FindTicket(dirs, cwd, addr)
	var addrErr *tickets.AddressError
	if errors.As(err, &addrErr) && addrErr.Code == tickets.CodeMalformedAddress {
		if project, epic, ok := parseEpicArg(addr); ok {
			if jsonOut {
				return &tickets.AddressError{Code: tickets.CodeEpicJSON, Msg: "--json is not supported for an epic address"}
			}
			if section != "" {
				return showEpicSection(dirs, cwd, project, epic, section, filter, opts.Exists, w)
			}
			return showEpic(dirs, cwd, project, epic, brief, w)
		}
	}
	if err != nil {
		return err
	}
	if brief {
		return errors.New("--brief only applies to an epic address")
	}
	if filter != nil {
		return errors.New("--tickets only applies to an epic address")
	}
	if section != "" {
		if t.ReadErr == "" && !schema.HasSection(t.Body, section) && !schema.IsOptionalSection(section) && !opts.Exists {
			return fmt.Errorf("no section %s in %s", section, a)
		}
		return printTicketSection(a, t, section, w)
	}
	if err := printTicket(a, t, jsonOut, w); err != nil || jsonOut {
		return err
	}
	return printBlockers(dirs, cwd, a, t, w)
}

// printTicketSection prints the ticket's address and title, then the named
// section; a ticket without the section prints nothing.
func printTicketSection(a tickets.Address, t tickets.Ticket, section string, w io.Writer) error {
	if t.ReadErr != "" {
		return fmt.Errorf("%s: %s", a, t.ReadErr)
	}
	if !schema.HasSection(t.Body, section) {
		return nil
	}
	_, err := fmt.Fprintf(w, "%s  %s\n%s\n\n", a, t.Title, schema.Section(t.Body, section))
	return err
}

// resolveEpic finds the ticket root and project for an epic argument whose
// project may be empty (the cwd project), and checks the epic exists.
func resolveEpic(dirs config.Dirs, cwd, project, name string) (root, resolved, path string, err error) {
	if project == "" {
		root, err = tickets.RootForDirs(dirs, cwd)
		project = tickets.ProjectName(root)
	} else {
		root, err = ticketref.ProjectRoot(dirs, cwd, project)
	}
	if err != nil {
		return "", "", "", err
	}
	path, err = tickets.EpicTicketMDPath(root, project, name)
	if err != nil {
		return "", "", "", err
	}
	return root, project, path, nil
}

// ticketFilter is a parsed --tickets value. A number selects every ticket with
// that number, a lettered id only the ticket with exactly that id.
type ticketFilter struct {
	numbers map[int]bool
	ids     map[string]bool
}

func (f *ticketFilter) selects(t tickets.Ticket) bool {
	return f.numbers[t.Number] || f.ids[t.Identifier]
}

var letteredIDRe = regexp.MustCompile(`^\d+[[:alpha:]]\d*$`)

// parseTicketFilter parses a --tickets value such as "15-18,20,21a". An empty
// value returns nil, meaning every ticket.
func parseTicketFilter(s string) (*ticketFilter, error) {
	if s == "" {
		return nil, nil
	}
	f := &ticketFilter{numbers: map[int]bool{}, ids: map[string]bool{}}
	for part := range strings.SplitSeq(s, ",") {
		entry := strings.TrimSpace(part)
		if letteredIDRe.MatchString(entry) {
			f.ids[tickets.PadID(entry)] = true
			continue
		}
		lo, hi, isRange := strings.Cut(entry, "-")
		from, err := strconv.Atoi(lo)
		to := from
		if err == nil && isRange {
			to, err = strconv.Atoi(hi)
		}
		if err != nil || from < 0 || to < from {
			return nil, fmt.Errorf("--tickets: bad entry %q, want numbers or ranges like 15-18,20, with lettered ids listed one by one (18b,21c1)", entry)
		}
		for n := from; n <= to; n++ {
			f.numbers[n] = true
		}
	}
	return f, nil
}

// showEpicSection prints the named section of the epic's own body, then of
// each of the epic's tickets (limited to the ones filter selects when it is
// non-nil). A section found nowhere is an error unless it is optional; with
// exists the caller reports absence through the exit code instead.
func showEpicSection(dirs config.Dirs, cwd, project, name, section string, filter *ticketFilter, exists bool, w io.Writer) error {
	root, project, _, err := resolveEpic(dirs, cwd, project, name)
	if err != nil {
		return err
	}
	epics, err := tickets.Load(root)
	if err != nil {
		return err
	}
	var found bool
	for _, epic := range epics {
		if epic.Name != name {
			continue
		}
		if schema.HasSection(epic.Body, section) {
			found = true
			if _, err := fmt.Fprintf(w, "%s\n\n", schema.Section(epic.Body, section)); err != nil {
				return err
			}
		}
		for _, t := range epic.Tickets {
			if filter != nil && !filter.selects(t) {
				continue
			}
			if t.ReadErr == "" && schema.HasSection(t.Body, section) {
				found = true
			}
			a := tickets.Address{Project: project, Epic: name, ID: t.Identifier}
			if err := printTicketSection(a, t, section, w); err != nil {
				return err
			}
		}
	}
	if !found && !schema.IsOptionalSection(section) && !exists {
		return fmt.Errorf("no section %s in epic %s", section, name)
	}
	return nil
}

// parseEpicArg accepts "project:epic", or a bare epic slug, which leaves
// project empty for the cwd project to fill in.
func parseEpicArg(s string) (project, epic string, ok bool) {
	if project, epic, ok := tickets.ParseEpicAddress(s); ok {
		return project, epic, true
	}
	if s == "" || strings.ContainsAny(s, ":/ \t\n") {
		return "", "", false
	}
	return "", s, true
}

// showEpicNextID prints the epic's highest ticket id and open ticket count, for
// callers that would otherwise list the whole epic to learn them.
func showEpicNextID(dirs config.Dirs, cwd, addr string, w io.Writer) error {
	project, name, ok := parseEpicArg(addr)
	if !ok {
		return fmt.Errorf("--next-id only applies to an epic address, got %q", addr)
	}
	root, _, _, err := resolveEpic(dirs, cwd, project, name)
	if err != nil {
		return err
	}
	epics, err := tickets.Load(root)
	if err != nil {
		return err
	}
	var highest tickets.Ticket
	open := 0
	for _, epic := range epics {
		if epic.Name != name {
			continue
		}
		for _, t := range epic.Tickets {
			if highest.Identifier == "" || tickets.CompareIDs(t, highest) > 0 {
				highest = t
			}
			if !t.IsTerminal() {
				open++
			}
		}
	}
	id := highest.Identifier
	if id == "" {
		id = "none"
	}
	_, err = fmt.Fprintf(w, "highest id: %s, open: %d\n", id, open)
	return err
}

// showEpic prints the epic's ticket.md verbatim, then one line per ticket.
// With brief it prints only the ticket lines, each with its type.
func showEpic(dirs config.Dirs, cwd, project, name string, brief bool, w io.Writer) error {
	root, project, path, err := resolveEpic(dirs, cwd, project, name)
	if err != nil {
		return err
	}
	entry, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	epics, err := tickets.Load(root)
	if err != nil {
		return err
	}
	var out strings.Builder
	if !brief {
		fmt.Fprintf(&out, "%s:%s\npath: %s\n%s", project, name, path, entry)
		if len(entry) > 0 && entry[len(entry)-1] != '\n' {
			out.WriteString("\n")
		}
		out.WriteString("\ntickets:\n")
	}
	for _, epic := range epics {
		if epic.Name != name {
			continue
		}
		for _, t := range epic.Tickets {
			if brief {
				fmt.Fprintf(&out, "%s:%s/%s  %s  %s  %s\n", project, name, t.Identifier, t.Status, t.Type, t.Title)
				continue
			}
			fmt.Fprintf(&out, "%s  %s  %s\n", t.Identifier, t.Status, t.Title)
		}
	}
	_, err = io.WriteString(w, out.String())
	return err
}

func printTicket(a tickets.Address, t tickets.Ticket, jsonOut bool, w io.Writer) error {
	if t.ReadErr != "" {
		return fmt.Errorf("%s: %s", a, t.ReadErr)
	}
	blocked := t.BlockedBy
	if blocked == nil {
		blocked = []string{}
	}
	if jsonOut {
		return cmdbase.EncodeProvenance(w, ticketShowJSON{
			Address: a.String(), Title: t.Title, Type: t.Type, Status: t.Status,
			Parent: t.Parent, Agent: t.Agent, BlockedBy: blocked, Path: t.Path, Body: t.Body,
		}, cmdbase.ViaDirect, cmdbase.CallerActor(os.Getwd))
	}
	fmt.Fprintf(w, "%s  %s\n", a, t.Title)
	fmt.Fprintf(w, "status: %s\ntype: %s\n", t.Status, t.Type)
	if t.Parent != nil {
		fmt.Fprintf(w, "parent: %s\n", *t.Parent)
	}
	if t.Agent != "" {
		fmt.Fprintf(w, "agent: %s\n", t.Agent)
	}
	if len(blocked) > 0 {
		fmt.Fprintf(w, "blocked_by: %s\n", strings.Join(blocked, ", "))
	}
	fmt.Fprintf(w, "path: %s\n%s", t.Path, t.Body)
	if !strings.HasSuffix(t.Body, "\n") {
		fmt.Fprintln(w)
	}
	events, err := ticketlog.ReadLog(t.Path)
	if err != nil {
		return err
	}
	if rounds := ticketlog.RenderRounds(events); rounds != "" {
		fmt.Fprintf(w, "\n%s", rounds)
	}
	return nil
}
