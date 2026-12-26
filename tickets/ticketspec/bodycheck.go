package ticketspec

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/tickets/mockmisses"
	"github.com/elentok/gx/tickets/schema"
)

// BodyChecker holds what the checks of one manifest's bodies share.
type BodyChecker struct {
	// Entries are the manifest's, with the bodies that exist (LoadBodies).
	Entries []ManifestEntry
	// Written are the slugs left out of Entries because their tickets exist.
	Written map[string]bool
	// Existing are the epic's tickets that a blocked_by ID can name.
	Existing []LintEntry
	Env      LintEnv
	// ProjectDir and MapName place the mock files a body names.
	ProjectDir, MapName string
	// Canon maps a follow-up address to its canonical form.
	Canon   func(string) string
	Removed mockmisses.Removed
}

// LoadBodies reads the manifest's entries and their bodies. Unlike
// ParseManifest it requires no body: other writers may still be on theirs.
func LoadBodies(manifestPath string) ([]ManifestEntry, error) {
	entries, err := LoadEntries(manifestPath)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		// A missing body is reported when its own ticket is checked.
		if b, err := os.ReadFile(filepath.Join(filepath.Dir(manifestPath), entries[i].BodyFile)); err == nil {
			entries[i].Body = string(b)
		}
	}
	return entries, nil
}

// BodyReport is everything wrong with one body, by check, so that each caller
// can apply its own override flags. Warnings refuse nothing.
type BodyReport struct {
	Marker                                           bool
	Empty, Claims, Invalid, Shape, Refs, Group, Mock []string
	Warnings                                         []string
}

// MarkerProblem is the text of a body with an unwritten `draft` part.
const MarkerProblem = "body still has a " + DraftMarker + " marker; write every part it marks"

// Problems is every refusal, in one list.
func (r BodyReport) Problems() []string {
	var out []string
	if r.Marker {
		out = append(out, MarkerProblem)
	}
	return append(out, slices.Concat(r.Empty, r.Claims, r.Invalid, r.Shape, r.Refs, r.Group, r.Mock)...)
}

// ClaimMissesOnly reports that the body is refused by the claim lint alone.
func (r BodyReport) ClaimMissesOnly() bool {
	return len(r.Claims) > 0 && len(r.Problems()) == len(r.Claims)
}

// Check runs on the body of e every publish check that its writer can fix.
func (c BodyChecker) Check(e ManifestEntry) BodyReport {
	r := BodyReport{Marker: HasDraftMarker(e.Body)}
	for _, section := range []string{"What to build", "Acceptance criteria"} {
		if schema.Section(e.Body, section) == "" {
			r.Empty = append(r.Empty, fmt.Sprintf("## %s is empty", section))
		}
	}
	if _, styling, _ := splitHeading(schema.Section(e.Body, "Mock check"), stylingFactsHeading); schema.HasSection(e.Body, "Mock check") && styling == "" {
		r.Empty = append(r.Empty, "## Mock check: "+stylingFactsHeading+" is missing or empty")
	}

	entry := LintEntry{Name: e.Slug, Type: e.Type, Body: e.Body, BlockedBy: e.BlockedBy}
	all := slices.Clone(c.Existing)
	for _, o := range SliceOrder(c.Entries) {
		all = append(all, LintEntry{Name: o.Slug, Type: o.Type, Body: o.Body, BlockedBy: o.BlockedBy})
		if o.Slug == e.Slug {
			entry.BlockedBy = o.BlockedBy
		}
	}
	report := LintClaims([]LintEntry{entry}, all, c.Env)
	for _, f := range report.Misses {
		switch {
		case f.Text == draftMarkerMiss: // reported as Marker
		case f.Refuses:
			r.Claims = append(r.Claims, f.Text)
		default:
			r.Warnings = append(r.Warnings, f.Text)
		}
	}
	for _, f := range report.Warnings {
		r.Warnings = append(r.Warnings, f.Text)
	}

	if err := validateBody(e); err != nil {
		r.Invalid = []string{err.Error()}
	}
	r.Shape = PublishShapeMisses(e.Type, e.Body, e.ExpectedContextWindow)
	r.Refs = c.refProblems(e)
	var from []string
	for _, addr := range e.From {
		from = append(from, c.Canon(addr))
	}
	r.Group = GroupCriteriaMisses(from, e.Body, c.Canon)
	r.Mock = mockmisses.Misses(c.ProjectDir, c.MapName, e.Body, c.Removed)
	return r
}

// validateBody runs the ticket validation over e's body under a stand-in ID.
func validateBody(e ManifestEntry) error {
	t := schema.Ticket{ID: "01", Status: schema.StatusOpen, Type: schema.TicketType(e.Type), ExpectedContextWindow: e.ExpectedContextWindow}
	raw, err := schema.MarshalTicket(t, "\n"+strings.Trim(e.Body, "\n")+"\n")
	if err != nil {
		return err
	}
	_, err = schema.ParseTicketFromRaw(string(raw), "01-"+e.Slug+".md")
	return err
}

// refProblems lists the {{slug}} references of e that name no entry, or one
// that does not block it.
func (c BodyChecker) refProblems(e ManifestEntry) []string {
	known := map[string]bool{CommitSlug: true}
	maps.Copy(known, c.Written)
	for _, o := range c.Entries {
		known[o.Slug] = true
	}
	var out []string
	for _, m := range placeholderRe.FindAllStringSubmatch(e.Body, -1) {
		if s := m[1]; s != "" && !known[s] {
			known[s] = true // report it once
			out = append(out, fmt.Sprintf("body references unknown slug {{%s}}", s))
		}
	}
	for _, ref := range (&Manifest{Entries: c.Entries}).UnorderedRefs() {
		if ref.From == e.Slug && slices.ContainsFunc(c.Entries, func(o ManifestEntry) bool { return o.Slug == ref.To }) {
			out = append(out, fmt.Sprintf("body refers to {{%s}}, which does not block it; add %s to blocked_by", ref.To, ref.To))
		}
	}
	return out
}
