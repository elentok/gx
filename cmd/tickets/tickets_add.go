package tickets

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicname"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/promotecopy"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/slicelookup"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/ticketmove"
	"github.com/elentok/gx/tickets/ticketspec"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"
)

// runTicketsAdd atomically allocates the next ticket ID for epicPath (a
// flat sibling with no parent, a lettered child of parent, or the next
// number under a lettered parent regardless of whether parent itself
// already carries trailing digits — see ticketmove.NextTicketID) and writes a
// minimal stub ticket file for the caller to fill in, printing the created
// file's path to w. The stub is written status: draft — held-back work that
// never enters an epic's frontier — so a freshly allocated, still-empty
// ticket can never be handed to an agent; `set --status open` is what
// promotes it once the body has real content. slug must be non-empty — it
// becomes the stub's filename suffix (<id>-<slug>.md), so the file is written
// with a real name instead of a placeholder the caller has to remember to
// rename.
func runTicketsAdd(d Deps, epicPath, parent, slug string, w io.Writer) error {
	path, err := CreateTicket(epicPath, parent, slug, nil, addFrontmatter{}, AddOptions{})
	if err != nil {
		return err
	}
	// The address, like everywhere else the CLI names a ticket: `set` and
	// `section` accept it to fill the stub in, and `show` gives the path.
	return PingAndPrintTicketRef(d.Env, path, false, w)
}

// runTicketsAddBody is runTicketsAdd for agents: the ticket arrives with its
// body and is written open in that one write (no draft stub to promote), and
// the output names it by address — an agent never needs the file path.
//
// The fields come from flags (see addFieldFlags) or, kept for older callers,
// from a frontmatter block opening the body: its settable fields are merged in
// rather than written as a second block. See BodyFrontmatter.
func runTicketsAddBody(d Deps, epicPath, parent, slug, body string, flags addFrontmatter, opts AddOptions, jsonOut bool, w, stderr io.Writer) error {
	fm, text, err := BodyFrontmatter(body)
	if err != nil {
		return err
	}
	if err := fm.merge(flags); err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("empty body; refusing to create an open ticket with no content")
	}
	if fm.Parent != "" {
		if parent != "" && parent != fm.Parent {
			return fmt.Errorf("--parent %s conflicts with the body's parent: %s", parent, fm.Parent)
		}
		parent = fm.Parent
		// ResolveAddTarget saw only the flag's parent.
		if err := ticketref.RefuseAgedOutParent(filepath.Clean(epicPath), parent); err != nil {
			return err
		}
	}
	if err := lintAddedClaims(d, epicPath, slug, fm.Type, text, fm.BlockedBy, opts, stderr); err != nil {
		if opts.AllowFileOverlap {
			return err
		}
		return withFileOverlaps(err, epicPath, parent, slug, text, fm)
	}
	if err := refuseMissingMocks(epicPath, text); err != nil {
		return err
	}
	if opts.OpenDifferences {
		if parent == "" {
			return fmt.Errorf("--%s needs --parent", OpenDifferencesFlag)
		}
		if opts.NoMockCheck {
			return fmt.Errorf("--%s cannot be combined with --%s", OpenDifferencesFlag, NoMockCheckFlag)
		}
	}
	if parent != "" {
		if err := refuseHandedStates(d, epicPath, parent, text); err != nil {
			return err
		}
	}
	var link *forkLink
	if parent != "" && !opts.NoMockCheck {
		if link, err = checkForkProgress(d, epicPath, parent, text, opts.OpenDifferences); err != nil {
			return err
		}
	}
	path, err := CreateTicket(epicPath, parent, slug, &text, fm, opts)
	if err != nil {
		return err
	}
	if link != nil {
		if err := copyMockStates(link, path); err != nil {
			// Remove the child just made, so the same add can be retried.
			log := ticketlog.LogPath(path)
			for _, f := range []string{path, path + ".lock", log, log + ".lock"} {
				if rmErr := os.Remove(f); rmErr != nil && !errors.Is(rmErr, fs.ErrNotExist) {
					return fmt.Errorf("copying the mock states failed: %w; removing %s also failed: %v", err, f, rmErr)
				}
			}
			return fmt.Errorf("nothing was added: copying the mock states failed: %w", err)
		}
	}
	if fm.ID != "" && stderr != nil {
		if got := ticketref.TicketLabel(path); !strings.HasSuffix(got, "/"+fm.ID) {
			fmt.Fprintf(stderr, "warning: body says id %q; the allocated id wins: %s\n", fm.ID, got)
		}
	}
	return PingAndPrintTicketRef(d.Env, path, jsonOut, w)
}

// refuseMissingMocks fails with every mock file body names that does not exist,
// before CreateTicket makes the epic directory. Publish has no override either.
func refuseMissingMocks(epicPath, body string) error {
	abs, err := filepath.Abs(epicPath)
	if err != nil {
		return err
	}
	projectDir, epic := filepath.Dir(abs), filepath.Base(abs)
	design, err := slicelookup.DesignOrSelf(projectDir, epic)
	if err != nil {
		return err
	}
	misses := mockmisses.Misses(projectDir, design, body, mockapprovals.RemovedIn(abs))
	if len(misses) == 0 {
		return nil
	}
	return errors.New("refusing to add the ticket:\n" + strings.Join(misses, "\n"))
}

// addFrontmatter is what `add --body` takes from a frontmatter block at the
// top of the body: the settable fields, plus id and status, which are checked
// rather than written. Any other field refuses the add.
type addFrontmatter struct {
	ID                    string   `yaml:"id"`
	Status                string   `yaml:"status"`
	BlockedBy             []string `yaml:"blocked_by"`
	Type                  string   `yaml:"type"`
	ExpectedContextWindow int      `yaml:"expected_context_window"`
	Commitless            bool     `yaml:"commitless"`
	Parent                string   `yaml:"parent"`
	Category              string   `yaml:"category"`

	// set names the fields given, by YAML name, so a zero value given
	// (commitless: false) still conflicts with the same field from a flag.
	set map[string]bool
}

// AddOptions change how a ticket is added. Only SourceEpics and UrgentMark are
// written to it.
type AddOptions struct {
	// AllowFileOverlap is --allow-file-overlap.
	AllowFileOverlap bool
	// AllowClaimMisses is --allow-claim-misses.
	AllowClaimMisses bool
	// SourceEpics is the project:epic list a follow-up was filed from.
	SourceEpics []string
	// UrgentMark is the mark a follow-up is filed with.
	UrgentMark schema.UrgentMark
	// NoMockCheck is --no-mock-check.
	NoMockCheck bool
	// OpenDifferences is --open-differences.
	OpenDifferences bool
}

// addFieldFlags are add's per-field flags, keyed by flag name, with the YAML
// field each one sets — the same fields a body frontmatter block sets.
var addFieldFlags = []struct{ flag, field string }{
	{"blocked-by", "blocked_by"},
	{"type", "type"},
	{"expected-context-window", "expected_context_window"},
	{"commitless", "commitless"},
	{"category", "category"},
}

// fieldFlags reads the addFieldFlags passed on fs into an addFrontmatter,
// parsing them as `tickets set` does. An omitted --blocked-by is no blockers.
func fieldFlags(fs *pflag.FlagSet) (addFrontmatter, error) {
	fm := addFrontmatter{set: map[string]bool{}}
	for _, f := range addFieldFlags {
		if !fs.Changed(f.flag) {
			continue
		}
		fm.set[f.field] = true
		v, _ := fs.GetString(f.flag)
		switch f.flag {
		case "blocked-by":
			if v != "" {
				fm.BlockedBy = strings.Split(v, ",")
			}
		case "type":
			fm.Type = v
		case "expected-context-window":
			n, err := strconv.Atoi(v)
			if err != nil {
				return fm, fmt.Errorf("--expected-context-window %q: want a non-negative integer", v)
			}
			fm.ExpectedContextWindow = n
		case "commitless":
			b, err := strconv.ParseBool(v)
			if err != nil {
				return fm, fmt.Errorf("--commitless %q: want true or false", v)
			}
			fm.Commitless = b
		case "category":
			fm.Category = v
		}
	}
	return fm, fm.validate()
}

// merge applies the fields flags set onto fm, refusing any field fm's body
// frontmatter already set: two sources for one field is a caller mistake.
func (fm *addFrontmatter) merge(flags addFrontmatter) error {
	for _, f := range addFieldFlags {
		if flags.set[f.field] && fm.set[f.field] {
			return fmt.Errorf("--%s conflicts with the body's %s; set it in one place", f.flag, f.field)
		}
	}
	if flags.set["blocked_by"] {
		fm.BlockedBy = flags.BlockedBy
	}
	if flags.set["type"] {
		fm.Type = flags.Type
	}
	if flags.set["expected_context_window"] {
		fm.ExpectedContextWindow = flags.ExpectedContextWindow
	}
	if flags.set["commitless"] {
		fm.Commitless = flags.Commitless
	}
	if flags.set["category"] {
		fm.Category = flags.Category
	}
	return nil
}

// validate checks fm's enum and range fields, wherever they came from.
func (fm addFrontmatter) validate() error {
	switch schema.Status(fm.Status) {
	case "", schema.StatusOpen, schema.StatusDraft:
	default:
		return fmt.Errorf("status %q; a new ticket is open or draft", fm.Status)
	}
	if fm.Type != "" && !schema.TicketType(fm.Type).Valid() {
		return fmt.Errorf("unknown type %q", fm.Type)
	}
	if !schema.Category(fm.Category).Valid() {
		return fmt.Errorf("invalid category %q, want bug or idea", fm.Category)
	}
	if fm.ExpectedContextWindow < 0 {
		return errors.New("expected_context_window must not be negative")
	}
	if fm.ExpectedContextWindow > 0 && fm.ExpectedContextWindow < schema.MinExpectedContextWindow {
		return fmt.Errorf("expected_context_window %d is under %d; write full tokens (20000), not K (20)", fm.ExpectedContextWindow, schema.MinExpectedContextWindow)
	}
	return nil
}

// BodyFrontmatter splits a leading frontmatter block off body and validates
// it. A body with no block returns a zero addFrontmatter and body unchanged.
func BodyFrontmatter(body string) (addFrontmatter, string, error) {
	var fm addFrontmatter
	yamlPart, text, ok := schema.SplitFrontmatter(strings.TrimLeft(body, "\n"))
	if !ok {
		return fm, body, nil
	}
	dec := yaml.NewDecoder(strings.NewReader(yamlPart))
	dec.KnownFields(true)
	if err := dec.Decode(&fm); err != nil && !errors.Is(err, io.EOF) {
		return fm, "", fmt.Errorf("body frontmatter: %w (settable: blocked_by, type, expected_context_window, commitless, parent, category)", err)
	}
	var keys map[string]any
	if err := yaml.Unmarshal([]byte(yamlPart), &keys); err != nil {
		return fm, "", fmt.Errorf("body frontmatter: %w", err)
	}
	fm.set = map[string]bool{}
	for k := range keys {
		fm.set[k] = true
	}
	if err := fm.validate(); err != nil {
		return fm, "", fmt.Errorf("body frontmatter: %w", err)
	}
	return fm, text, nil
}

// CreateTicket allocates the next id under the epic lock and writes the new
// ticket file, returning its path. A nil body writes the empty draft stub; a
// non-nil body writes an open ticket carrying it, with fm's fields applied.
func CreateTicket(epicPath, parent, slug string, body *string, fm addFrontmatter, opts AddOptions) (string, error) {
	if slug == "" {
		return "", errors.New("slug is required")
	}

	epicPath = filepath.Clean(epicPath)
	// Checked before anything is created, so a refusal leaves no epic behind.
	if filepath.Base(epicPath) == tickets.FollowUpsEpic && fm.Category == "" {
		return "", &tickets.AddressError{Code: tickets.CodeCategoryRequired, Msg: "a ticket filed into " + tickets.FollowUpsEpic + " needs a category (bug or idea)"}
	}
	if err := refuseHeldNewEpic(epicPath); err != nil {
		return "", err
	}
	// Also repairs an existing epic directory that has no ticket.md.
	if err := os.MkdirAll(filepath.Join(epicPath, "issues"), 0755); err != nil {
		return "", err
	}
	if err := epicstamp.WriteEpicTicketMD(epicPath, schema.StatusOpen); err != nil {
		return "", err
	}

	epic, unlock, err := ticketmove.LoadLockedEpic(epicPath)
	if err != nil {
		return "", err
	}
	defer unlock()

	id, err := ticketmove.NextTicketID(*epic, parent)
	if err != nil {
		return "", err
	}

	if body != nil && parent != "" {
		if dup := liveSiblingWithTitle(*epic, parent, tickets.BodyTitle(*body, id)); dup != "" {
			return "", &tickets.AddressError{Code: tickets.CodeDuplicateTicket, Msg: fmt.Sprintf("%s already files this title under parent %s (a retried add?); nothing created", dup, parent)}
		}
	}

	path := filepath.Join(epicPath, "issues", fmt.Sprintf("%s-%s.md", id, slug))
	t := schema.Ticket{
		ID:     schema.TicketID(id),
		Status: schema.StatusDraft,
		Type:   schema.TypeImplement,
	}
	if parent != "" {
		parentID := schema.TicketID(parent)
		t.Parent = &parentID
	}

	address, ok := tickets.AddressOfPath(path, id)
	if !ok {
		return "", fmt.Errorf("no address for new ticket %s", path)
	}
	t.StampCreated(time.Now().UTC(), address.String())

	text := fmt.Sprintf(
		"\n# %s\n\n## What to build\n\n\n## Test seams\n\n\n## Acceptance criteria\n\n- [ ] \n",
		id,
	)
	if body != nil {
		t.Status = schema.StatusOpen
		text = "\n" + strings.Trim(*body, "\n") + "\n"
		if fm.Status != "" {
			t.Status = schema.Status(fm.Status)
		}
		if fm.Type != "" {
			t.Type = schema.TicketType(fm.Type)
		}
		t.BlockedBy = parseCSVIDs(strings.Join(fm.BlockedBy, ","))
		t.ExpectedContextWindow = fm.ExpectedContextWindow
		t.Commitless = fm.Commitless
		t.Category = schema.Category(fm.Category)
		t.SourceEpics = opts.SourceEpics
		t.UrgentMark = opts.UrgentMark
		if text, err = carryVerifyTable(*epic, t, text); err != nil {
			return "", err
		}
	}

	if err := checkChildEstimate(t); err != nil {
		return "", err
	}
	if err := tickets.CheckBlockedByWrite(path, t); err != nil {
		return "", fmt.Errorf("rejecting blocked_by: %w", err)
	}
	if body != nil && !opts.AllowFileOverlap {
		added := ticketspec.NewTicket{Name: slug, ID: id, Type: string(t.Type), Body: text, Parent: parent, BlockedBy: t.BlockedBy}
		if err := errors.Join(ticketspec.NewTicketOverlaps(epicPath, epic.Tickets, added)...); err != nil {
			return "", err
		}
	}

	out, err := schema.MarshalTicket(t, text)
	if err != nil {
		return "", fmt.Errorf("marshaling ticket: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, out, 0644); err != nil {
		return "", fmt.Errorf("writing ticket %s: %w", path, err)
	}

	if _, err := schema.ParseTicket(path); err != nil {
		return "", fmt.Errorf("ticket %s failed validation: %w", path, err)
	}
	return path, nil
}

// refuseHeldNewEpic refuses to create the epic folder epicPath at a name an
// unfinished promote holds: a promote retry takes such a folder for the charted
// Design and removes the saved copy. Only the held case refuses; add may still
// create an epic whose name epicname.Refuse rejects for another reason.
func refuseHeldNewEpic(epicPath string) error {
	abs, err := filepath.Abs(epicPath)
	if err != nil {
		return err
	}
	if _, err := os.Stat(abs); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	projectDir, name := filepath.Dir(abs), filepath.Base(abs)
	if why, err := promotecopy.Held(projectDir, name, ""); err != nil || why == "" {
		return err
	}
	return epicname.Refuse(projectDir, tickets.ProjectName(projectDir), name)
}

// isImplementChild reports whether t is an open implement ticket with a parent,
// the only kind the child estimate checks cover.
func isImplementChild(t schema.Ticket) bool {
	return t.Status == schema.StatusOpen && t.Type == schema.TypeImplement && t.Parent != nil
}

// checkChildEstimate refuses an open implement ticket with a parent and no
// estimate (a fork published without one gives the overrun flag and the finish
// checks nothing to compare with), or with one over the split limit. Callers
// run it only when a ticket becomes open, so tickets already open stay as they
// are.
func checkChildEstimate(t schema.Ticket) error {
	if isImplementChild(t) && t.ExpectedContextWindow <= 0 {
		return fmt.Errorf("an implement ticket with a parent cannot open without a context estimate; pass --expected-context-window <tokens>")
	}
	return checkChildSize(t)
}

// checkChildSize is the split limit half of checkChildEstimate.
func checkChildSize(t schema.Ticket) error {
	if !isImplementChild(t) || t.ExpectedContextWindow <= ticketspec.SplitLimitTokens {
		return nil
	}
	return fmt.Errorf("expected_context_window %d is over the split limit %d for an implement ticket with a parent; split the remaining work into two or more child tickets, each at or under %d",
		t.ExpectedContextWindow, ticketspec.SplitLimitTokens, ticketspec.SplitLimitTokens)
}

// liveSiblingWithTitle returns the address of a ticket under parent in epic
// that is not done or cancelled and has title, or "". An empty title never
// matches: untitled tickets are not duplicates of each other.
func liveSiblingWithTitle(epic tickets.Epic, parent, title string) string {
	if title == "" {
		return ""
	}
	for _, s := range epic.Tickets {
		if s.Parent == nil || *s.Parent != parent || s.Title != title {
			continue
		}
		if s.Status == string(schema.StatusDone) || s.Status == string(schema.StatusCancelled) {
			continue
		}
		return ticketref.TicketLabel(s.Path)
	}
	return ""
}

// PrintTicketRef prints the ticket at path by address, or as {address, path}
// JSON.
func PrintTicketRef(path string, jsonOut bool, w io.Writer) error {
	return printTicketLabel(ticketref.TicketLabel(path), path, jsonOut, w)
}

// PingAndPrintTicketRef is PrintTicketRef after a write: it also pings a
// running server. The label is read before the ping, because the ping starts
// the judge, which can move the file and leave only its path to print.
func PingAndPrintTicketRef(env cmdbase.Env, path string, jsonOut bool, w io.Writer) error {
	label := ticketref.TicketLabel(path)
	ticketref.PingLabels(env.Dial(), label)
	return printTicketLabel(label, path, jsonOut, w)
}

func printTicketLabel(label, path string, jsonOut bool, w io.Writer) error {
	if !jsonOut {
		_, err := fmt.Fprintln(w, label)
		return err
	}
	return cmdbase.WriteStamped(w, struct {
		Address string `json:"address"`
		Path    string `json:"path"`
	}{label, path}, cmdbase.ViaDirect, cmdbase.CallerActor(os.Getwd))
}
