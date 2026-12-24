package tickets

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/repair"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/oneoff"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/ticketmove"
)

// ticketsSchemaText is gx tickets schema's entire output, verbatim from
// .scratch/ralph-tickets-visibility/issues/02-tickets-set-cli.md's Answer:
// plain text an agent skill can quote directly as instructions, not a format
// meant to be parsed programmatically.
const ticketsSchemaText = `Ticket frontmatter fields:

Settable fields:
  status (enum, --status): draft, open. Orchestration statuses (claimed, done,
    paused, cancelled) are the server's alone and refused here — gx
    claims, pauses and merges a ticket itself. Exception: in a map epic (ticket.md
    kind: map), claimed and done are settable, since nothing schedules a map.
    Required on every ticket. draft is held-back work: it never enters an epic's
    frontier, so no agent is ever handed it.
  blocked_by (comma-separated ticket IDs, --blocked-by): e.g. 01,03. A bare ID names a ticket in
    this epic; epic/06 (or project:epic/06 for this project) names one in another epic of the
    project. To wait on another epic's work, block on it this way — never pause the ticket as a
    stand-in. Dangling refs, another project's prefix and cycles are refused before writing.
  parent (ticket ID, --parent): the ticket this one was produced from. Must name an
    existing ticket in the same epic, and may not point into this ticket's own fork
    subtree (that would make the fork graph cyclic) — both are rejected.
  type (enum, --type): implement, research, prototype, grilling, code-review, verify,
    conflict-resolution
  expected_context_window (non-negative int, --expected-context-window)
  model_ran (string, --model-ran): the model the session ran on. Set with model_expected
    by a model-mismatch pause.
  model_expected (string, --model-expected): the model the ticket's tier resolved to.
  tier_override (enum, --tier-override): light, worker, strongest. A one-time tier for the
    ticket's next launch, cleared when that launch starts. A resume with --tier sets it.
  long_ticket_turns (non-negative int, --long-ticket-turns): the assistant-turn count at which
    the long-ticket alert fired. Set by the server; 0 clears it.
  commitless (bool, --commitless): true/false. Set true when you intentionally finish an
    iteration with no commit (e.g. exploration concluded no code change was warranted) —
    pair it with a status that doesn't leave the ticket claimed (done),
    or it's still treated as an unresolved iteration.
  behaviour_changed (enum, --behaviour-changed): yes, no. A fix ticket's report of whether
    the fix changed behaviour; unset means not reported.

Agent-only settable fields:
  iteration_status (enum, --iteration-status): working, asking, finished. The
    agent's own self-report for the current claim, distinct from status. This report
    can only start a merge, never conclude one — gx's own commit count and
    cherry-pick decide whether the ticket is actually merged. Never pair finished with
    --status=done: the merge status is gx's alone to write. A finished report for a ticket
    whose iteration branch has commits is refused unless ` + "`gx check`" + ` recorded a passing
    run of the worktree's current tree. When the only failures are flakes or pre-existing
    failures, file a follow-up per failing test and pass --check-failures <addr,addr>,
    or pass --known-failures <addr> when one follow-up already tracks the whole failing set.
    Each failing test (or its parent test, for a subtest) must appear in the title or
    Problem section of one of the given follow-ups, or the finish is refused. The address
    of the ticket a follow-up was promoted into is accepted too: it stands for each of its
    promoted follow-ups.

Read-only fields (gx-managed, not settable via ` + "`set`" + `):
  id — ticket identity, fixed at creation
  actual_context_window — stamped by ralphloop at merge time
  prefix_tokens — context every session starts with, stamped by gx; actual minus
    prefix is the ticket's work
  elapsed_time — stamped by ralphloop at merge time
  mutes — notification throttles tripped for this ticket (event type + timestamp),
    machine-written only
  iteration_finished_at (RFC3339 timestamp) — stamped when an agent reports
    --iteration-status finished, cleared otherwise
  claimed_at (RFC3339 timestamp) — stamped on every move into claimed, including a
    re-claim after a start-over or resume; cleared with done_at
  done_at (RFC3339 timestamp) — stamped when the ticket moves into done, cleared by
    a new claim
  exported_at (RFC3339 timestamp) — when gx exported the ticket
  created_at (RFC3339 timestamp) — when the ticket was created
  scheduled_for (RFC3339 timestamp) — the set time a Schedule meant this run for; written only by the server's scheduler
  original_address — the address the ticket was created under or, for a promoted
    ticket, the follow-up address(es) it came from; a string, or a list when several;
    kept when it moves
  cancelled_at (RFC3339 timestamp) — when the ticket was cancelled
  total_tokens — input + output + cache writes + cache reads over every session; a
    stamped 0 is different from unset, and actual_cost is stamped whenever it is
  had_codex — true when the ticket had a Codex session
  friction — pauses by reason, run events by type, pause endings by source, total
    paused time and the durations of person-ended pauses

Other frontmatter fields:
  category (enum): bug, idea. Optional on any ticket.
  agent (string): the agent that runs the ticket (claude, codex). Read at claim; a missing
    or unknown value runs the project's default agent. Written when the ticket is created.
  type evolve: a commitless, top-level-only ticket (it may not have a parent).

Epic frontmatter fields:

An epic's ticket.md may set kind: map to mark a wayfinder map epic: hand-driven,
never scheduled by the server.

` + "`tickets set project:epic`" + ` (or ` + "`tickets epic set`" + `) writes an epic's kind (map, loop), status
(draft, open), destination_unconfirmed, design_step (map only: chart, resolve-tickets, spec,
review, grill-findings, create-tickets, branch, done; --allow-backward to move to an earlier
step) and blocked_by (whole-epic tokens such as other or
project:other: the whole epic waits on them, checked like a ticket's); created_at, completed_at, merged_at, queued_at, evolved_at, evolve_skipped,
evolve_ticket and the stats fields below are refused (server-stamped), except that a map epic
takes completed_at (an RFC3339 timestamp or now; a map already completed keeps its first value). ` + "`tickets section project:epic`" + ` writes a body section of its ticket.md.

An epic's ticket.md also holds epic-level timing. These fields are gx-managed, not
settable via ` + "`tickets set`" + `, and unset until gx stamps them.
  started_at (RFC3339 timestamp) — when work on the epic began
  created_at (RFC3339 timestamp) — when the epic was created
  completed_at (RFC3339 timestamp) — when the epic's last ticket merged (a map: when its
    <map>-impl epic was created)
  merged_at (RFC3339 timestamp) — when the epic's branch merged into its target
    (stamped by the server or ` + "`gx merge`" + `); a merged epic is one with merged_at set
  queued_at (RFC3339 timestamp) — when the epic was first added to the queue (stamped once
    by the server; epics queued earlier fall back to started_at, then merged_at)
  pr_number (int), pr_url — the epic's pull request (stamped by the server; zero when absent)
  archived_at, archived_workspace, branch_name — archive and rename state (stamped by the server; empty when absent)
  range_base, range_tip — the Epic range as full SHAs (stamped by the server; empty when absent)
  design_gx_version (map only) — the gx version that first saved the Design's step numbers
  design_step_stats (map only) — spec, claim_check, review and ticket_writing, each with
    seconds, cost and tokens; a value that cannot be measured is absent, not 0
  design_writer_stats (map only) — one entry per writer number: writer, tickets,
    seconds, cost, peak_context and tool_calls
  design_faults (map only) — failed_writers, restarted_writers, refused_hand_ins,
    spec_redrafts, review_findings, scope_findings and wrong_claims
  design_build_cost (map only) — the cost of building the Design per implementation ticket
  lines_added, lines_removed — lines the epic's branch added and removed
  total_tokens — input + output + cache writes + cache reads over every session of every
    ticket; a stamped 0 is different from unset, and actual_cost is stamped whenever it is
  had_codex — true when any of the epic's tickets had a Codex session
  friction — pauses by reason, run events by type, pause endings by source, total
    paused time and the durations of person-ended pauses, summed over the epic

Evolve fields (optional, validated):
  evolved_at (RFC3339 timestamp), evolve_skipped (bool), evolve_ticket (address),
  destination_unconfirmed (bool), design_step (map epics only)
`

func newTicketsSetCmd(d Deps) *cobra.Command {
	var (
		status                string
		blockedBy             string
		parent                string
		ticketType            string
		expectedContextWindow string
		commitless            string
		iterationStatus       string
	)

	cmd := &cobra.Command{
		Use:   "set <addr|path>",
		Short: "validated, sparse frontmatter writes to a ticket, by address or file path",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			// Before the ref is resolved, so every kind of address gets this answer.
			if c.Flags().Changed("body") {
				return errors.New("`tickets set` writes frontmatter only: change a body section with " +
					"`gx tickets section <addr> <heading> -`, or create a ticket with its body with " +
					"`gx tickets add ... --body -`")
			}
			path, err := ticketref.ResolveWriteRef(d.dirs(), d.Getwd, args[0])
			if err != nil {
				return err
			}
			return runTicketsSet(d.dirs(), c, path, c.OutOrStdout(), d.Getwd, d.Dial())
		},
	}

	cmd.Flags().StringVar(&status, "status", "", "set the status field")
	cmd.Flags().StringVar(&blockedBy, "blocked-by", "", "set blocked_by (comma-separated ticket IDs)")
	cmd.Flags().StringVar(&parent, "parent", "", "set parent")
	cmd.Flags().StringVar(&ticketType, "type", "", "set the type field")
	cmd.Flags().StringVar(&expectedContextWindow, "expected-context-window", "", "set expected_context_window")
	cmd.Flags().String("model-ran", "", "set model_ran")
	cmd.Flags().String("model-expected", "", "set model_expected")
	cmd.Flags().String("tier-override", "", "set tier_override (light, worker, strongest)")
	cmd.Flags().String("long-ticket-turns", "", "set long_ticket_turns")
	cmd.Flags().StringVar(&commitless, "commitless", "", "set commitless (true/false)")
	cmd.Flags().String("behaviour-changed", "", "set behaviour_changed (yes, no)")
	cmd.Flags().String("premise-rejected", "", "with --iteration-status finished: the reason the premise cannot hold; unsettled mock states then go to the Person via `gx tickets ask`; not stored")
	cmd.Flags().StringVar(&iterationStatus, "iteration-status", "", "set the iteration_status field (working, asking, finished)")
	cmd.Flags().String("known-failures", "", "with --iteration-status finished: follow-up addresses that track the failing tests of the last `gx check` run; one address covers the whole failing set; each failing test must be named in a follow-up's title or Problem")
	cmd.Flags().String("check-failures", "", "with --iteration-status finished: follow-up addresses (comma-separated), one per failing test of the last `gx check` run")

	// Declared only so a write attempt is refused with a clear message rather
	// than cobra's generic unknown-flag error.
	cmd.Flags().String("exported-at", "", "refused: exported_at is gx-managed")
	_ = cmd.Flags().MarkHidden("exported-at")
	cmd.Flags().String("body", "", "refused: set writes no body")
	_ = cmd.Flags().MarkHidden("body")

	// Epic address only (project:epic): the settable epic fields.
	cmd.Flags().String("kind", "", "epic only: set kind (map, loop, backlog or initiative; never to or from backlog or initiative)")
	cmd.Flags().String("destination-unconfirmed", "", "epic only: set destination_unconfirmed (true/false)")
	cmd.Flags().String("design-step", "", "map epic only: set design_step ("+strings.Join(tickets.DesignStepNames(), ", ")+")")
	cmd.Flags().Bool("allow-backward", false, "map epic only: allow --design-step to move to an earlier step")
	for _, field := range epicwrite.EpicServerStamped {
		flag := strings.ReplaceAll(field, "_", "-")
		cmd.Flags().String(flag, "", "refused: "+field+" is server-stamped")
		_ = cmd.Flags().MarkHidden(flag)
	}

	cmd.Flags().Bool("json", false, "emit {address, path, updated, via, actor} JSON instead of text")

	return cmd
}

// RunEpicSet is runTicketsSet for an epic's ticket.md, validated against the
// epic schema rather than the ticket one. A server-stamped field refuses with
// tickets.CodeServerStamped before anything is written.
func RunEpicSet(dirs config.Dirs, c *cobra.Command, path string, w io.Writer, getwd func() (string, error), dial func() (*apiclient.Client, error)) error {
	epicDir := filepath.Dir(path)
	// Nothing completes a map by itself unless a -impl epic appears, so a person may.
	handCompletable := tickets.IsMapEpic(epicDir)
	for _, field := range epicwrite.EpicServerStamped {
		if field == "completed_at" && handCompletable {
			continue
		}
		if c.Flags().Changed(strings.ReplaceAll(field, "_", "-")) {
			return &tickets.AddressError{Code: tickets.CodeServerStamped, Msg: fmt.Sprintf("%s: %s is server-stamped and not settable via `tickets set`", ticketref.TicketLabel(path), field)}
		}
	}

	var (
		update    epicwrite.EpicUpdate
		blockedBy *[]string
		changed   []string
	)
	if c.Flags().Changed("kind") {
		v, _ := c.Flags().GetString("kind")
		update.Kind = &v
		changed = append(changed, "kind="+v)
	}
	if c.Flags().Changed("status") {
		v, _ := c.Flags().GetString("status")
		update.Status = &v
		changed = append(changed, "status="+v)
	}
	if c.Flags().Changed("destination-unconfirmed") {
		v, _ := c.Flags().GetString("destination-unconfirmed")
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("%s: --destination-unconfirmed %q: want true or false", ticketref.TicketLabel(path), v)
		}
		update.DestinationUnconfirmed = &b
		changed = append(changed, "destination_unconfirmed="+v)
	}
	if c.Flags().Changed("design-step") {
		v, _ := c.Flags().GetString("design-step")
		update.DesignStep = &v
		update.AllowBackward, _ = c.Flags().GetBool("allow-backward")
		changed = append(changed, "design_step="+v)
	}
	if handCompletable && c.Flags().Changed("completed-at") {
		v, _ := c.Flags().GetString("completed-at")
		at := time.Now().UTC()
		if v != "now" {
			var err error
			if at, err = time.Parse(time.RFC3339, v); err != nil {
				return fmt.Errorf("%s: --completed-at %q: want an RFC3339 timestamp or now", ticketref.TicketLabel(path), v)
			}
		}
		update.CompletedAt = &at
		records, err := conversations.DirIn(dirs)
		if err != nil {
			return err
		}
		update.ConversationsDir = records
		changed = append(changed, "completed_at="+at.Format(time.RFC3339))
	}
	if c.Flags().Changed("blocked-by") {
		v, _ := c.Flags().GetString("blocked-by")
		refs := []string{}
		if v != "" {
			refs = strings.Split(v, ",")
		}
		if err := tickets.CheckEpicBlockedByWrite(path, refs); err != nil {
			return fmt.Errorf("%s: rejecting --blocked-by %s: %w", ticketref.TicketLabel(path), v, err)
		}
		blockedBy = &refs
		changed = append(changed, "blocked_by="+v)
	}
	if len(changed) == 0 {
		return fmt.Errorf("%s: an epic takes --kind, --status, --destination-unconfirmed and --blocked-by (a map also --design-step and --completed-at)", ticketref.TicketLabel(path))
	}
	if len(changed) > 1 || blockedBy == nil {
		if err := epicwrite.UpdateEpicFields(path, update); err != nil {
			return fmt.Errorf("%s: %w", ticketref.TicketLabel(path), err)
		}
	}
	if blockedBy != nil {
		if _, err := epicwrite.SetEpicBlockers(path, *blockedBy, nil, nil); err != nil {
			return fmt.Errorf("%s: %w", ticketref.TicketLabel(path), err)
		}
	}
	label := ticketref.TicketLabel(path)
	ticketref.PingLabels(dial, label)

	if jsonOut, _ := c.Flags().GetBool("json"); jsonOut {
		return cmdbase.WriteStamped(w, struct {
			Address string   `json:"address"`
			Path    string   `json:"path"`
			Updated []string `json:"updated"`
		}{label, path, changed}, cmdbase.ViaDirect, cmdbase.CallerActor(getwd))
	}
	fmt.Fprintf(w, "%s: updated (%s)\n", label, strings.Join(changed, ", "))
	return nil
}

// ticketSetField is one entry in the ordered flag-to-field table
// runTicketsSet drives: the flag's name, and how to apply its (string) value
// to a *schema.Ticket. Keeping the table ordered (rather than ranging over
// cmd.Flags()) makes the "updated (field=value, ...)" summary deterministic.
type ticketSetField struct {
	flag  string
	field string // YAML field name, for the success summary
	apply func(t *schema.Ticket, value string)
}

var ticketSetFields = []ticketSetField{
	{"status", "status", func(t *schema.Ticket, v string) { t.Status = schema.Status(v) }},
	{"blocked-by", "blocked_by", func(t *schema.Ticket, v string) { t.BlockedBy = parseCSVIDs(v) }},
	{"parent", "parent", func(t *schema.Ticket, v string) { t.Parent = parseIDPtr(v) }},
	{"type", "type", func(t *schema.Ticket, v string) { t.Type = schema.TicketType(v) }},
	{"expected-context-window", "expected_context_window", func(t *schema.Ticket, v string) {
		n, _ := strconv.Atoi(v)
		t.ExpectedContextWindow = n
	}},
	{"model-ran", "model_ran", func(t *schema.Ticket, v string) { t.ModelRan = v }},
	{"model-expected", "model_expected", func(t *schema.Ticket, v string) { t.ModelExpected = v }},
	{"tier-override", "tier_override", func(t *schema.Ticket, v string) { t.TierOverride = v }},
	{"long-ticket-turns", "long_ticket_turns", func(t *schema.Ticket, v string) {
		n, _ := strconv.Atoi(v)
		t.LongTicketTurns = max(n, 0)
	}},
	{"commitless", "commitless", func(t *schema.Ticket, v string) {
		b, _ := strconv.ParseBool(v)
		t.Commitless = b
	}},
	{"behaviour-changed", "behaviour_changed", func(t *schema.Ticket, v string) { t.BehaviourChanged = v }},
	{"iteration-status", "iteration_status", func(t *schema.Ticket, v string) { t.IterationStatus = schema.IterationStatus(v) }},
}

// parseIDPtr returns nil for an empty value (clearing the field), or a
// pointer to the parsed TicketID otherwise.
func parseIDPtr(value string) *schema.TicketID {
	if value == "" {
		return nil
	}
	id := schema.TicketID(value)
	return &id
}

// parseCSVIDs splits a comma-separated flag value into TicketIDs. An
// explicitly passed empty string clears the field: strings.Split("", ",")
// would otherwise yield a single empty-string element, so that case is
// special-cased to nil.
func parseCSVIDs(value string) []schema.TicketID {
	if value == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	ids := make([]schema.TicketID, len(parts))
	for i, p := range parts {
		ids[i] = schema.TicketID(p)
	}
	return ids
}

// orchestrationStatuses are the statuses `set` no longer writes: claims, pauses,
// merging and cancellation belong to the server's orchestration path.
var orchestrationStatuses = map[schema.Status]bool{
	schema.StatusClaimed:      true,
	schema.StatusDone:         true,
	schema.StatusLegacyAnswer: true,
	schema.StatusLegacyRepair: true,
	schema.StatusPaused:       true,
	schema.StatusCancelled:    true,
}

// mapEpicStatuses are the orchestration statuses `set` does write for a ticket
// in a map epic: nothing schedules a map, so a person claims and closes its
// decision tickets by hand.
var mapEpicStatuses = map[schema.Status]bool{
	schema.StatusClaimed: true,
	schema.StatusDone:    true,
}

// inMapEpic reports whether path is a ticket under <epic>/issues/ of a map epic.
func inMapEpic(path string) bool {
	issuesDir := filepath.Dir(path)
	return filepath.Base(issuesDir) == "issues" && tickets.IsMapEpic(filepath.Dir(issuesDir))
}

// closeHint tells an agent that asked for `done` which verb closes this kind
// of ticket; empty for every other refused status.
func closeHint(path string, s schema.Status) string {
	if s != schema.StatusDone {
		return ""
	}
	issuesDir := filepath.Dir(path)
	if filepath.Base(issuesDir) == "issues" && filepath.Base(filepath.Dir(issuesDir)) == tickets.FollowUpsEpic {
		return ". To close a follow-up, run `gx tickets close <addr>`"
	}
	return ". Do not close this ticket yourself: the server closes it after you report finished (`gx tickets set <addr> --iteration-status finished`)"
}

// mapDoneStamp is the tokens and cost to stamp when c closes a map epic's
// ticket, from its recorded conversations; nil when nothing should be stamped.
func mapDoneStamp(dirs config.Dirs, c *cobra.Command, path string) (*conversations.Totals, error) {
	if v, _ := c.Flags().GetString("status"); !c.Flags().Changed("status") || schema.Status(v) != schema.StatusDone || !inMapEpic(path) {
		return nil, nil
	}
	return mapTicketTotals(dirs, path)
}

// mapTicketTotals sums the recorded conversations of the map ticket at path;
// nil when none count, so nothing is stamped.
func mapTicketTotals(dirs config.Dirs, path string) (*conversations.Totals, error) {
	current, err := schema.ParseTicket(path)
	if err != nil {
		return nil, err
	}
	root, err := conversations.DirIn(dirs)
	if err != nil {
		return nil, err
	}
	sum, ok, err := conversations.SumTotals(root, ticketref.TicketLabel(path), current.CreatedAt)
	if err != nil || !ok {
		return nil, err
	}
	return &sum, nil
}

// runTicketsSet applies every flag actually passed on c to path's ticket via
// schema.UpdateTicket, then prints a summary of just the fields changed this
// call. Flags never passed leave their Ticket field exactly as parsed.
func runTicketsSet(dirs config.Dirs, c *cobra.Command, path string, w io.Writer, getwd func() (string, error), dial func() (*apiclient.Client, error)) error {
	if ticketref.IsEpicTicketMD(path) {
		return RunEpicSet(dirs, c, path, w, getwd, dial)
	}
	var waivedNote string
	if c.Flags().Changed("exported-at") {
		return fmt.Errorf("%s: exported_at is gx-managed and not settable via `tickets set`", path)
	}

	// agentOpen is an iteration agent's --status open, which only ever writes
	// the status of a draft.
	var agentOpen bool
	if c.Flags().Changed("status") {
		status, _ := c.Flags().GetString("status")
		s := schema.Status(status)
		if orchestrationStatuses[s] && !(mapEpicStatuses[s] && inMapEpic(path)) {
			return fmt.Errorf("%s: --status %s is an orchestration status; the server owns it, `tickets set` only moves a ticket between draft and open (or, in a kind: map epic, claims and closes it)%s", path, status, closeHint(path, s))
		}
		if err := checkFinishedOneOffGuard(path); err != nil {
			return err
		}
		if err := checkAgentStatusGuard(path, schema.Status(status), getwd); err != nil {
			return err
		}
		if err := checkPausedJudgeGuard(path); err != nil {
			return err
		}
		if s == schema.StatusOpen {
			_, onAgentBranch := isRalphLoopBranch(getwd)
			agentOpen = onAgentBranch
			current, err := schema.ParseTicket(path)
			// Nothing is being opened when an agent repeats the open.
			if !agentOpen || err != nil || current.Status != schema.StatusOpen {
				if err := checkBodyBeforeOpen(path); err != nil {
					return err
				}
			}
		}
	}

	if err := checkChildEstimateOnSet(c, path); err != nil {
		return err
	}

	if c.Flags().Changed("iteration-status") {
		if err := checkIterationStatusFinishedGuard(c, path); err != nil {
			return err
		}
		if err := checkBehaviourReportGuard(c, path); err != nil {
			return err
		}
		if err := checkFinishedGuard(dirs, c, path, getwd, &waivedNote); err != nil {
			return err
		}
	}
	if err := checkOpenQuestionGuard(c, path); err != nil {
		return err
	}

	if c.Flags().Changed("parent") {
		parent, _ := c.Flags().GetString("parent")
		unlock, err := lockEpicForParentWrite(path, parent)
		if err != nil {
			return err
		}
		if unlock != nil {
			// Held across the write below on purpose: validating and
			// releasing first would let two agents re-parenting at once each
			// validate against their own snapshot and jointly close a cycle
			// neither of them saw.
			defer unlock()
		}
	}

	if c.Flags().Changed("blocked-by") {
		current, err := schema.ParseTicket(path)
		if err != nil {
			return err
		}
		blockedBy, _ := c.Flags().GetString("blocked-by")
		current.BlockedBy = parseCSVIDs(blockedBy)
		if err := tickets.CheckBlockedByWrite(path, current); err != nil {
			return fmt.Errorf("%s: rejecting --blocked-by %s: %w", ticketref.TicketLabel(path), blockedBy, err)
		}
	}

	var outcome setOutcome

	stamp, err := mapDoneStamp(dirs, c, path)
	if err != nil {
		return err
	}
	err = schema.UpdateTicket(path, func(t *schema.Ticket) {
		outcome = applySetFlags(c, t, agentOpen)
		if stamp != nil {
			tokens := int64(stamp.TotalTokens)
			t.TotalTokens = &tokens
			t.ActualCost = stamp.Cost
		}
		if c.Flags().Changed("iteration-status") {
			t.IterationFinishedAt = time.Time{}
			if t.IterationStatus == schema.IterationStatusFinished {
				t.IterationFinishedAt = time.Now().UTC()
			}
		}
	})
	if err != nil {
		return err
	}
	label := ticketref.TicketLabel(path)
	ticketref.PingLabels(dial, label)
	if jsonOut, _ := c.Flags().GetBool("json"); jsonOut {
		return cmdbase.WriteStamped(w, struct {
			Address string   `json:"address"`
			Path    string   `json:"path"`
			Updated []string `json:"updated"`
		}{label, path, outcome.changed}, cmdbase.ViaDirect, cmdbase.CallerActor(getwd))
	}
	if outcome.statusKept {
		fmt.Fprintf(w, "%s: already open, status unchanged\n", label)
	}
	if !outcome.statusKept || len(outcome.changed) > 0 {
		fmt.Fprintf(w, "%s: updated (%s)\n", label, strings.Join(outcome.changed, ", "))
	}
	if waivedNote != "" {
		fmt.Fprintln(w, waivedNote)
	}
	return nil
}

// setOutcome is what applySetFlags reports about one write.
type setOutcome struct {
	changed    []string // field=value, nil when nothing changed unless statusKept
	statusKept bool     // an agent's open on a ticket that is not a draft
}

// applySetFlags applies the changed flags to t. Call it under the write lock:
// the server may have claimed the ticket since the guard read it, and writing
// open would revert the claim.
func applySetFlags(c *cobra.Command, t *schema.Ticket, agentOpen bool) setOutcome {
	wasDraft := t.Status == schema.StatusDraft
	wasCommitless := t.IsCommitless()
	out := setOutcome{statusKept: agentOpen && !wasDraft}
	if out.statusKept {
		out.changed = []string{}
	}
	for _, f := range ticketSetFields {
		if !c.Flags().Changed(f.flag) || (out.statusKept && f.flag == "status") {
			continue
		}
		value, _ := c.Flags().GetString(f.flag)
		f.apply(t, value)
		out.changed = append(out.changed, fmt.Sprintf("%s=%s", f.field, value))
	}
	// A fork closes its commitful placeholder as commitless; base is
	// meaningless then and validation rejects the pair. Only the
	// transition clears it, so authoring-time rejection is unchanged.
	if !wasCommitless && t.IsCommitless() {
		t.Base = ""
	}
	return out
}

// checkFinishedOneOffGuard refuses a status write that would reopen a one-off
// that is over.
func checkFinishedOneOffGuard(path string) error {
	// A relative path hides the epic directory the check reads.
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if !oneoff.IsOneOffTicket(abs) {
		return nil
	}
	current, err := schema.ParseTicket(abs)
	if err != nil {
		return err
	}
	if oneoff.IsFinishedOneOff(abs, string(current.Status)) {
		return fmt.Errorf("%s: this one-off is finished (%s); its status can no longer change", path, current.Status)
	}
	return nil
}

// checkPausedJudgeGuard refuses a status write that would lift a paused judge's
// pause by hand.
func checkPausedJudgeGuard(path string) error {
	current, err := schema.ParseTicket(path)
	if err != nil {
		return err
	}
	if msg := current.JudgeRefusal(ticketref.TicketLabel(path)); msg != "" {
		return errors.New(msg)
	}
	return nil
}

// checkAgentStatusGuard is the merge-decision guard rail: it refuses a
// --status write from an iteration agent's own worktree unless it's the one
// promotion mid-flight forking depends on, draft -> open, or a repeat of it on
// an open ticket, which runTicketsSet never writes. The guard is keyed
// off the caller's git branch rather than a flag or env var — see
// .scratch/no-silent-stalls/issues/11-cli-status-guard.md for why branch is
// the accident-resistant signal here. It is a guard rail, not a boundary: an
// agent that changes directory out of its worktree evades it as easily as it
// could alias a flag away, and that's fine — the failure mode being defended
// against is a stale instruction, not an adversary. getwd failing, or the
// branch not matching "ralph-loop/*", both mean no guard: unrecognised is
// never treated as a false refusal, so hand-driven epics keep working
// exactly as they do today.
func checkAgentStatusGuard(path string, newStatus schema.Status, getwd func() (string, error)) error {
	branch, ok := isRalphLoopBranch(getwd)
	if !ok {
		return nil
	}

	if newStatus == schema.StatusOpen {
		current, err := schema.ParseTicket(path)
		if err == nil && (current.Status == schema.StatusDraft || current.Status == schema.StatusOpen) {
			return nil
		}
	}

	return fmt.Errorf(
		"%s: --status %s refused from a ralph-loop/* branch (%s); an iteration agent may only promote a draft ticket to open, the merge status is gx's to set",
		path, newStatus, branch,
	)
}

// lockEpicForTicket loads the epic owning path under the epic's allocation
// lock — the same lock `gx tickets add` takes to allocate ids — and returns
// it alongside the loaded copy of path's own ticket. Only tickets living
// under the tracker's <epic>/issues/<file>.md layout have an epic to load: for
// anything else (ad-hoc files) every return value is nil, including the
// error, and the caller skips its epic-wide check. target is nil when the epic
// loaded but doesn't list path. The caller must call unlock (when non-nil),
// and must keep holding it for as long as it needs the loaded graph to stay
// authoritative.
func lockEpicForTicket(path string) (epic *tickets.Epic, target *tickets.Ticket, unlock func(), err error) {
	issuesDir := filepath.Dir(path)
	if filepath.Base(issuesDir) != "issues" {
		return nil, nil, nil, nil
	}

	epic, unlock, err = ticketmove.LoadLockedEpic(filepath.Dir(issuesDir))
	if err != nil {
		return nil, nil, nil, err
	}

	absPath, err := filepath.Abs(path)
	if err != nil {
		unlock()
		return nil, nil, nil, err
	}
	for i := range epic.Tickets {
		if tp, absErr := filepath.Abs(epic.Tickets[i].Path); absErr == nil && tp == absPath {
			target = &epic.Tickets[i]
			break
		}
	}
	return epic, target, unlock, nil
}

// lockEpicForParentWrite validates the parent graph path's epic would have
// once path's parent became parentID, and hands back the still-held epic lock
// so the caller can write under it. A rejected edge returns an error with the
// lock already released and nothing written.
func lockEpicForParentWrite(path, parentID string) (unlock func(), err error) {
	epic, target, unlock, err := lockEpicForTicket(path)
	if err != nil {
		return nil, fmt.Errorf("validating parent before writing: %w", err)
	}
	if target == nil {
		return unlock, nil
	}

	if parentID == "" {
		// Clearing a parent only ever removes an edge, so no graph it was
		// part of can become invalid.
		return unlock, nil
	}
	target.Parent = &parentID
	if err := epic.ValidateParentGraph(); err != nil {
		unlock()
		return nil, fmt.Errorf("%s: rejecting --parent %s: %w", path, parentID, err)
	}
	return unlock, nil
}

// checkIterationStatusFinishedGuard validates --iteration-status's value.
// Per no-silent-stalls Story 26/27, an agent's finished report can only start
// a merge, never conclude one — the zero-commit fault check belongs solely
// to ralphloop's own merge path, which has real git access to count
// commits (tickets 07/08), not to a CLI-visible proxy flag. Earlier this
// guard demanded --status=done alongside a non-commitless finished report,
// but checkAgentStatusGuard refuses that same --status write from a
// ralph-loop/* branch, leaving no call an iteration agent could legally make;
// see .scratch/conflict-lifecycle/issues/06-status-guard-contradiction-research.md.
func checkIterationStatusFinishedGuard(c *cobra.Command, path string) error {
	v, _ := c.Flags().GetString("iteration-status")
	if schema.IterationStatus(v) == schema.IterationStatusBlocked {
		return fmt.Errorf("%s: only `gx tickets block <addr> --on <addr>` writes --iteration-status blocked", path)
	}
	if !schema.IterationStatus(v).Valid() {
		return fmt.Errorf("%s: --iteration-status %s is invalid; want working, asking, or finished", path, v)
	}
	return nil
}

// checkOpenQuestionGuard keeps a self-reported pause meaning "the latest
// question is open": moving a paused ticket to open, or reporting
// --iteration-status asking, both need a question in the log, and
// the refusal names the verb that writes one (ask) or ends one (answer).
func checkOpenQuestionGuard(c *cobra.Command, path string) error {
	var verb string
	if v, _ := c.Flags().GetString("iteration-status"); c.Flags().Changed("iteration-status") &&
		schema.IterationStatus(v) == schema.IterationStatusAsking {
		verb = "ask"
	}
	if v, _ := c.Flags().GetString("status"); c.Flags().Changed("status") && schema.Status(v) == schema.StatusOpen {
		current, err := schema.ParseTicket(path)
		if err != nil {
			return err
		}
		if current.PausedAsking() {
			verb = "answer"
		}
	}
	if verb == "" {
		return nil
	}
	evs, err := ticketlog.ReadLog(path)
	if err != nil {
		return err
	}
	if ticketlog.OpenQuestion(evs) != nil {
		return nil
	}
	return fmt.Errorf("%s: the log has no open question; use `gx tickets %s` instead of `tickets set`", ticketref.TicketLabel(path), verb)
}

// isRalphLoopBranch is the shared branch-detection logic behind
// checkAgentStatusGuard.
func isRalphLoopBranch(getwd func() (string, error)) (branch string, ok bool) {
	return repair.IsRalphLoopBranch(getwd)
}

// checkChildEstimateOnSet checks the ticket as this call would leave it, so
// --expected-context-window, --parent and --type count. A draft gets all of
// checkChildEstimate. Any other ticket is checked only for size, and only when
// this call opens it or changes its estimate.
func checkChildEstimateOnSet(c *cobra.Command, path string) error {
	if !c.Flags().Changed("status") && !c.Flags().Changed("expected-context-window") {
		return nil
	}
	before, err := schema.ParseTicket(path)
	if err != nil {
		return err
	}
	after := before
	for _, f := range ticketSetFields {
		if c.Flags().Changed(f.flag) {
			value, _ := c.Flags().GetString(f.flag)
			f.apply(&after, value)
		}
	}
	check := checkChildEstimate
	if before.Status != schema.StatusDraft {
		if before.Status == schema.StatusOpen && after.ExpectedContextWindow == before.ExpectedContextWindow {
			return nil
		}
		check = checkChildSize
	}
	if err := check(after); err != nil {
		return fmt.Errorf("%s: %w", ticketref.TicketLabel(path), err)
	}
	return nil
}

// checkBodyBeforeOpen refuses a --status open write for a ticket whose body
// is empty — the invariant "nothing schedulable is empty" is guarded here,
// at the draft-to-open transition, rather than at rest: schema.Validate (and
// so `gx tickets validate`) must keep accepting a body-less draft, since
// `gx tickets add` writes draft and then validates its own stub before
// returning.
func checkBodyBeforeOpen(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	body := schema.ParseBody(string(raw))
	if strings.TrimSpace(body) == "" {
		return fmt.Errorf("%s has an empty body; refusing to set status=open on a ticket with no content", path)
	}
	return nil
}
