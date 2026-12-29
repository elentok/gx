// Package epicwrite creates epics and writes their ticket.md.
package epicwrite

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/fsutil"
	"github.com/elentok/gx/projectlock"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicstamp"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/slicelookup"
	designslices "github.com/elentok/gx/tickets/slices"
	"gopkg.in/yaml.v3"
)

// EpicFields are the epic ticket.md fields a caller may set. Everything else
// in an epic's frontmatter is server-stamped (see EpicServerStamped) or owned
// by another command, and refused when it arrives in a body.
type EpicFields struct {
	Kind                   string `yaml:"kind,omitempty"`
	Status                 string `yaml:"status,omitempty"`
	DestinationUnconfirmed bool   `yaml:"destination_unconfirmed,omitempty"`

	// ReadyFollowUps marks a Ready epic. Code sets it; a body may not (see
	// ParseEpicFields, which refuses the key).
	ReadyFollowUps bool `yaml:"ready_follow_ups,omitempty"`

	// Initiative and Milestone are for a map epic only.
	Initiative string `yaml:"initiative,omitempty"`
	Milestone  string `yaml:"milestone,omitempty"`

	// CreatedAt is stamped by CreateEpic. A caller-supplied value refuses.
	CreatedAt time.Time `yaml:"created_at,omitempty"`
}

// EpicServerStamped are the epic fields only the server writes.
// The land_block_* keys are stored epic frontmatter the server still writes.
var EpicServerStamped = []string{"created_at", "completed_at", "merged_at", "queued_at", "design_started_at", "design_gx_version", "design_step_stats", "design_writer_stats", "design_faults", "design_build_cost", "impl_step_stats", "land_block_kind", "land_block_reason", "land_block_files", "rebase_state", "rebase_reason", "rebase_push", "trunk_fast_forwarded_at", "trunk_conflict_backup", "trunk_conflict_files", "evolved_at", "evolve_skipped", "evolve_ticket", "lines_added", "lines_removed", "total_tokens", "actual_cost", "had_codex", "friction", "pr_number", "pr_url", "archived_at", "archived_workspace", "branch_name", "range_base", "range_tip", "ready_follow_ups", "removable_blockers"}

const epicSettableList = "kind, status, destination_unconfirmed, initiative, milestone"

// ParseEpicFields decodes a frontmatter block holding only settable epic
// fields. A server-stamped or unknown key refuses, naming which it is. The
// values are checked too (see validate).
func ParseEpicFields(yamlPart string) (EpicFields, error) {
	var f EpicFields
	var keys map[string]any
	if err := yaml.Unmarshal([]byte(yamlPart), &keys); err != nil {
		return f, fmt.Errorf("epic frontmatter: %w", err)
	}
	for key := range keys {
		switch key {
		case "kind", "status", "destination_unconfirmed", "initiative", "milestone":
		default:
			if slices.Contains(EpicServerStamped, key) {
				return f, fmt.Errorf("epic frontmatter: %s is server-stamped and cannot be set (settable: %s)", key, epicSettableList)
			}
			return f, fmt.Errorf("epic frontmatter: unknown field %q (settable: %s)", key, epicSettableList)
		}
	}
	if err := yaml.Unmarshal([]byte(yamlPart), &f); err != nil {
		return f, fmt.Errorf("epic frontmatter: %w", err)
	}
	if err := f.validate(); err != nil {
		return f, fmt.Errorf("epic frontmatter: %w", err)
	}
	return f, nil
}

// validate checks the values: kind is map, loop, backlog or initiative, status is
// draft or open (either may be empty, meaning not given). initiative and milestone
// are for a map; a known other kind refuses them.
func (f EpicFields) validate() error {
	if !f.CreatedAt.IsZero() {
		return errors.New("created_at is server-stamped and cannot be set")
	}
	switch f.Kind {
	case "", tickets.KindMap, tickets.KindLoop, tickets.KindBacklog, tickets.KindInitiative:
	default:
		return fmt.Errorf("kind %q; want map, loop, backlog or initiative", f.Kind)
	}
	if f.Kind != "" && f.Kind != tickets.KindMap && (f.Initiative != "" || f.Milestone != "") {
		return fmt.Errorf("initiative and milestone are for a map epic; this epic is kind: %s", f.Kind)
	}
	switch schema.Status(f.Status) {
	case "", schema.StatusOpen, schema.StatusDraft:
	default:
		return fmt.Errorf("status %q; a new epic is draft or open", f.Status)
	}
	return nil
}

// CreateEpic writes a new epic's ticket.md under projectDir. A body may open
// with its own frontmatter block of settable fields; kind and status given
// there and in fields must agree. Every check runs before the first write, so
// a refusal leaves the store untouched. An epic directory that already exists
// refuses, with or without a ticket.md. A map the new epic completes is
// stamped from the conversations recorded in conversationsDir.
func CreateEpic(conversationsDir, projectDir, name string, fields EpicFields, body string) (string, error) {
	path, _, err := CreateListedEpic(conversationsDir, projectDir, name, fields, body)
	return path, err
}

// CreateListedEpic is CreateEpic that also returns the path of the Design whose
// list took the new epic, or "".
func CreateListedEpic(conversationsDir, projectDir, name string, fields EpicFields, body string) (_, listedOn string, _ error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/:\\") {
		return "", "", fmt.Errorf("invalid epic name %q", name)
	}
	if err := fields.validate(); err != nil {
		return "", "", err
	}
	if yamlPart, text, ok := schema.SplitFrontmatter(strings.TrimLeft(body, "\n")); ok {
		fromBody, err := ParseEpicFields(yamlPart)
		if err != nil {
			return "", "", err
		}
		if fields, err = mergeEpicFields(fields, fromBody); err != nil {
			return "", "", err
		}
		body = text
	}
	if fields.Kind == "" {
		return "", "", errors.New("kind is required (map, loop, backlog or initiative)")
	}
	if err := fields.validate(); err != nil {
		return "", "", err
	}
	if fields.Status == "" {
		fields.Status = string(schema.StatusDraft)
	}

	epicPath := filepath.Join(projectDir, name)
	if _, err := os.Stat(epicPath); err == nil {
		return "", "", fmt.Errorf("epic %q already exists", name)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", "", err
	}
	if fields.Kind == tickets.KindBacklog {
		backlogs, err := tickets.BacklogNames(projectDir)
		if err != nil {
			return "", "", err
		}
		if len(backlogs) >= tickets.MaxBacklogs {
			return "", "", fmt.Errorf("project already has %d backlogs (the limit)", tickets.MaxBacklogs)
		}
	}

	fields.CreatedAt = time.Now().UTC()
	fm, err := yaml.Marshal(fields)
	if err != nil {
		return "", "", err
	}
	// Stamp the map before creating anything, so a failure leaves no new epic.
	mapPath, _, err := mapCompletedBy(projectDir, name, fields.Kind)
	if err != nil {
		return "", "", err
	}
	if mapPath != "" {
		if err := StampMapCompletion(conversationsDir, mapPath, fields.CreatedAt); err != nil {
			return "", "", err
		}
	}
	text := strings.Trim(body, "\n")
	if text == "" {
		text = "# " + name
	}
	if err := writeEpicFiles(projectDir, epicPath, "---\n"+string(fm)+"---\n\n"+text+"\n"); err != nil {
		return epicPath, "", err
	}
	// A failed append leaves no epic behind.
	if listedOn, err = ListFirstSlice(projectDir, name, fields.Kind); err != nil {
		return "", "", errors.Join(err, os.RemoveAll(epicPath))
	}
	return epicPath, listedOn, nil
}

// ListFirstSlice adds the epic to the list of the Design whose first Slice it
// is, when that list is empty, and returns that Design's path, or "". It runs
// after the epic exists, outside the project lock: the append takes the lock
// itself.
func ListFirstSlice(projectDir, name, kind string) (string, error) {
	mapPath, entry, err := mapCompletedBy(projectDir, name, kind)
	if err != nil || entry == nil {
		return "", err
	}
	if err := designslices.Append(mapPath, 0, *entry); err != nil {
		return "", err
	}
	return mapPath, nil
}

// writeEpicFiles creates the epic directory and its ticket.md under the
// project lock. The map stamp before it locked and released on its own.
func writeEpicFiles(projectDir, epicPath, content string) error {
	unlockProject, err := projectlock.Shared(projectDir)
	if err != nil {
		return err
	}
	defer unlockProject()
	if err := os.MkdirAll(filepath.Join(epicPath, "issues"), 0o755); err != nil {
		return err
	}
	// A link of a finished file: a kill leaves no partial ticket.md, and an
	// existing one is still refused.
	tmp := filepath.Join(epicPath, fmt.Sprintf("ticket.md.tmp-%d", os.Getpid()))
	if err := fsutil.WriteFileAtomic(tmp, []byte(content)); err != nil {
		return err
	}
	defer os.Remove(tmp)
	return os.Link(tmp, filepath.Join(epicPath, "ticket.md"))
}

// StampMapCompletion stamps the map at mapPath as completed at at: its
// completed_at, plus the tokens and cost of the conversations recorded against
// it or its tickets. A map created before gx recorded conversations, or with a
// conversation lacking totals, gets no tokens or cost. Stamping never
// overwrites, so the first completion wins.
func StampMapCompletion(conversationsDir, mapPath string, at time.Time) error {
	fields, err := mapCompletionFields(conversationsDir, mapPath, at)
	if err != nil {
		return err
	}
	return epicstamp.StampEpicFields(mapPath, fields)
}

// mapCompletionFields are the frontmatter keys StampMapCompletion writes. The
// conversations are read from conversationsDir.
func mapCompletionFields(conversationsDir, mapPath string, at time.Time) (map[string]any, error) {
	fields := map[string]any{"completed_at": at}
	label := tickets.ProjectName(filepath.Dir(mapPath)) + ":" + filepath.Base(mapPath)
	sum, ok, err := conversations.SumEpicTotals(conversationsDir, label, tickets.LoadEpicTicketMD(mapPath).CreatedAt)
	if err != nil {
		return nil, err
	}
	if ok {
		fields["total_tokens"] = int64(sum.TotalTokens)
		fields["actual_cost"] = sum.Cost
	}
	return fields, nil
}

// mapCompletedBy returns the map that creating the loop epic name completes,
// which is the map whose first Slice it is, or "". entry is set when the map's
// list does not hold that Slice yet.
func mapCompletedBy(root, name, kind string) (mapPath string, entry *designslices.Entry, err error) {
	if kind != tickets.KindLoop {
		return "", nil, nil
	}
	mapName, ok, err := slicelookup.DesignOf(root, name)
	if err != nil || !ok {
		return "", nil, err
	}
	mapPath = filepath.Join(root, mapName)
	if !tickets.IsMapEpic(mapPath) {
		return "", nil, nil
	}
	design := tickets.LoadEpicTicketMD(mapPath)
	design.Name = mapName // the loader leaves Name to its caller
	planned, err := designslices.ReadPlanned(mapPath)
	if err != nil {
		return "", nil, err
	}
	first := designslices.Of(mapName, design.Branch(), design.Slices, planned)[0]
	if first.Epic != name {
		return "", nil, nil
	}
	if len(design.Slices) > 0 {
		return mapPath, nil, nil
	}
	return mapPath, &first, nil
}

// mergeEpicFields combines the flag-supplied and body-supplied fields; a
// field set on both sides must agree.
func mergeEpicFields(flags, body EpicFields) (EpicFields, error) {
	for _, p := range []struct {
		name string
		dst  *string
		src  string
	}{{"kind", &flags.Kind, body.Kind}, {"status", &flags.Status, body.Status}, {"initiative", &flags.Initiative, body.Initiative}, {"milestone", &flags.Milestone, body.Milestone}} {
		switch {
		case p.src == "":
		case *p.dst == "":
			*p.dst = p.src
		case *p.dst != p.src:
			return flags, fmt.Errorf("--%s %s conflicts with the body's %s: %s", p.name, *p.dst, p.name, p.src)
		}
	}
	flags.DestinationUnconfirmed = flags.DestinationUnconfirmed || body.DestinationUnconfirmed
	return flags, nil
}
