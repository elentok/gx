package evolve

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/conversations"
	"github.com/elentok/gx/events"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/ralphloop/merge"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/ralphloop/runlog"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
	"github.com/elentok/gx/tickets/ticketgit"
	"github.com/elentok/gx/tickets/ticketlog"
	"github.com/elentok/gx/tickets/ticketspec"
)

// Flag names in the evolve inputs table. They are part of the JSON contract the
// gx-evolve skill reads.
const (
	flagPausedAnswer  = countPausedAnswer
	flagPausedRepair  = countPausedRepair
	flagRecovery      = "recovery"
	flagDeadlock      = "deadlock"
	flagConflict      = "conflict-hit"
	flagRelaunch      = "relaunch"
	flagNudge         = "nudge"
	flagOverrun       = "context-overrun"
	flagSlow          = "slow"
	flagSlowLaunch    = "slow-launch"
	flagMetricsAbsent = "metrics-missing"
	flagFixTickets    = "has-fix-tickets"
	flagHuh           = countHuh
)

// Severity tiers for the deep-read cap, highest first.
const (
	severityRest     = 0
	severityOverrun  = 1
	severityConflict = 2
	severityPaused   = 3
)

// InputsRow is one ticket, or a map's Design session, of the flag table.
type InputsRow struct {
	ID              string `json:"id"`
	Type            string `json:"type"`
	Parent          string `json:"parent,omitempty"`
	Status          string `json:"status"`
	ExpectedContext int    `json:"expected_context"`
	ActualContext   int    `json:"actual_context"`
	// WorkContext is ActualContext minus the session prefix: what the
	// context-overrun flag compares against ExpectedContext. Both are the
	// ticket's largest session. WorkApprox is true when the prefix is the
	// fallback, not a stamped value.
	WorkContext    int  `json:"work_context"`
	WorkApprox     bool `json:"work_approx,omitempty"`
	ElapsedSeconds int  `json:"elapsed_seconds"`
	// RateLimitWaitSeconds is the part of ElapsedSeconds the agent spent waiting
	// out a usage limit; the slow flag leaves it out.
	RateLimitWaitSeconds int `json:"rate_limit_wait_seconds,omitempty"`
	// PauseWaitSeconds is the part of ElapsedSeconds the ticket sat in pause
	// rounds waiting for a person; the slow flag leaves it out too.
	PauseWaitSeconds int            `json:"pause_wait_seconds,omitempty"`
	Cost             float64        `json:"cost"`
	Sessions         []string       `json:"sessions,omitempty"`
	ConflictSessions []string       `json:"conflict_sessions,omitempty"`
	Events           map[string]int `json:"events,omitempty"`
	// Merged is true when the epic's branch carries this ticket's
	// Ralph-Loop-Ticket trailer.
	Merged     bool     `json:"merged"`
	FixTickets []string `json:"fix_tickets,omitempty"`
	Flags      []string `json:"flags"`
	Severity   int      `json:"severity"`
	// GrillingRounds and Words are a map row's counted Grilling rounds and
	// words; both stay zero for a queue epic.
	GrillingRounds int `json:"grilling_rounds,omitempty"`
	Words          int `json:"words,omitempty"`
	// Digests lists the session digests written into the table's DigestDir.
	Digests []InputsDigest `json:"digests,omitempty"`
}

// InputsTable is what `gx evolve inputs` reports for one epic.
type InputsTable struct {
	Epic string `json:"epic"`
	// MedianElapsedSeconds is the baseline the slow flag compares against: the
	// median of elapsed time minus each ticket's rate-limit and pause waits.
	MedianElapsedSeconds int `json:"median_elapsed_seconds"`
	// Deadlocks counts epic-wide deadlock events, which carry no ticket.
	Deadlocks int `json:"deadlocks"`
	// DigestDir holds the text-only transcript digests the rows point at.
	DigestDir string      `json:"digest_dir"`
	Rows      []InputsRow `json:"rows"`
	// Slower and Flakes come from the check record and the brief index.
	// SlowerBaselineRuns is how many earlier full runs the baseline had; under
	// 5 there is no Slower row.
	Slower             []SlowerRow `json:"slower"`
	SlowerBaselineRuns int         `json:"slower_baseline_runs"`
	Flakes             []FlakeRow  `json:"flakes"`
	// FlakesNoTree counts failing check records skipped for lacking a tree id.
	FlakesNoTree int `json:"flakes_no_tree"`
	// Launches are the launch-timed rows: each launch over events.SlowLaunch
	// and the median when it is over.
	Launches []LaunchRow `json:"launches"`
	// MapFlags are the flags of a map itself, read from its body.
	MapFlags []string `json:"map_flags,omitempty"`
	// HuhClusters lists the Huh? questions of each map row flagged huh-cluster.
	HuhClusters []HuhCluster `json:"huh_clusters,omitempty"`
	// WriterRefusals lists the tickets whose writers were refused at hand-in,
	// with the text of the last refusal. Maps only.
	WriterRefusals []WriterRefusal `json:"writer_refusals,omitempty"`
	// LSP digests the language-server log in the epic's window; nil when there
	// is no state dir.
	LSP *LSPDigest `json:"lsp,omitempty"`
}

// buildInputsTable derives every row from frontmatter, the run log and the
// merged set; none of it needs a transcript. merged may be nil (no repo).
func buildInputsTable(t evolveTarget, homes metrics.SessionHomes, evs []runlog.Event, merged map[string]bool, recs []conversations.Record) (InputsTable, error) {
	e := t.epic
	forkParents := e.ForkParents()

	byTicket := map[string][]runlog.Event{}
	deadlocks := 0
	for _, ev := range evs {
		if ev.Type == string(events.Deadlocked) {
			deadlocks++
		}
		if ev.Ticket != "" {
			byTicket[ev.Ticket] = append(byTicket[ev.Ticket], ev)
		}
	}

	// A code-review ticket's fix tickets are its children, minus the forks
	// the loop itself opens (conflict resolution, investigation).
	fixes := map[string][]string{}
	for _, tk := range e.Tickets {
		p, ok := forkParents.Of(tk)
		if !ok || !p.IsCodeReview() {
			continue
		}
		if tk.Type == string(schema.TypeConflictResolution) || tk.Type == string(schema.TypeInvestigate) {
			continue
		}
		fixes[p.Identifier] = append(fixes[p.Identifier], tk.Identifier)
	}

	schemas := make([]schema.Ticket, len(e.Tickets))
	waits := make([]int, len(e.Tickets))
	pauseWaits := make([]int, len(e.Tickets))
	var elapsed []int
	for i, tk := range e.Tickets {
		sc, err := schema.ParseTicket(tk.Path)
		if err != nil {
			return InputsTable{}, fmt.Errorf("ticket %s: %w", tk.Identifier, err)
		}
		schemas[i] = sc
		waits[i] = rateLimitWait(sc.SessionIDs, byTicket[tk.Identifier])
		pauseWaits[i] = pauseWait(homes, tk.Path, sc.SessionIDs)
		if tk.ElapsedTime > 0 {
			elapsed = append(elapsed, adjustedElapsed(tk.ElapsedTime, waits[i], pauseWaits[i]))
		}
	}
	median := medianInt(elapsed)

	table := InputsTable{Epic: t.project + ":" + t.name, MedianElapsedSeconds: median, Deadlocks: deadlocks}
	for i, tk := range e.Tickets {
		sc := schemas[i]
		row := InputsRow{
			RateLimitWaitSeconds: waits[i],
			PauseWaitSeconds:     pauseWaits[i],
			ID:                   tk.Identifier,
			Type:                 tk.Type,
			Status:               tk.Status,
			ExpectedContext:      tk.ExpectedContextWindow,
			ActualContext:        tk.ActualContextWindow,
			ElapsedSeconds:       tk.ElapsedTime,
			Cost:                 tk.ActualCost,
			Merged:               merged[tk.Identifier],
			FixTickets:           fixes[tk.Identifier],
			Flags:                []string{},
		}
		row.WorkContext, row.WorkApprox = ticketspec.Work(tk)
		if tk.Parent != nil {
			row.Parent = *tk.Parent
		}
		row.Sessions, row.ConflictSessions, row.Events = digestTicketEvents(sc.SessionIDs, byTicket[tk.Identifier])
		huh, err := huhAnswers(tk.Path)
		if err != nil {
			return InputsTable{}, fmt.Errorf("ticket %s: %w", tk.Identifier, err)
		}
		if huh > 0 {
			if row.Events == nil {
				row.Events = map[string]int{}
			}
			row.Events[countHuh] = huh
		}
		if !e.IsMap {
			row.Flags = inputsFlags(tk, row, median)
			row.Severity = inputsSeverity(row.Flags)
		}
		table.Rows = append(table.Rows, row)
	}
	if e.IsMap {
		applyMapFlags(t, &table, recs)
		table.WriterRefusals = writerRefusals(t.epic.Path)
	} else {
		sort.SliceStable(table.Rows, func(i, j int) bool { return table.Rows[i].Severity > table.Rows[j].Severity })
	}
	return table, nil
}

// digestTicketEvents folds a ticket's run-log events into its session ids
// (frontmatter first, then iteration starts), its conflict-resolution
// sessions and per-type event counts.
func digestTicketEvents(frontmatter []string, evs []runlog.Event) (sessions, conflict []string, counts map[string]int) {
	add := func(list []string, id string) []string {
		if id == "" || slices.Contains(list, id) {
			return list
		}
		return append(list, id)
	}
	for _, id := range frontmatter {
		sessions = add(sessions, id)
	}
	for _, ev := range evs {
		if counts == nil {
			counts = map[string]int{}
		}
		counts[eventCountKey(ev)]++
		switch ev.Type {
		case string(events.IterationStarted):
			sessions = add(sessions, ev.AgentSession)
		case string(events.ConflictHit), string(events.ConflictResolved):
			conflict = add(conflict, ev.AgentSession)
		}
	}
	return sessions, conflict, counts
}

// Count keys for pause events, split by class so the flags can tell a question
// from a fault.
const (
	countPausedAnswer = "paused-answer"
	countPausedRepair = "paused-repair"
)

// countHuh is the Events count key, and the flag name, for answers sent as
// Huh?. They come from the ticket log, not the run log.
const countHuh = "huh"

// huhAnswers counts the pause.answer events of the ticket's log sent as Huh?.
func huhAnswers(ticketPath string) (int, error) {
	evs, err := ticketlog.ReadLog(ticketPath)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, ev := range evs {
		if ev.Type == ticketlog.EventPauseAnswer && ev.Huh {
			n++
		}
	}
	return n, nil
}

// eventCountKey is the per-type count key of ev: its type, except a pause,
// which is counted under its class.
func eventCountKey(ev runlog.Event) string {
	if ev.Type != string(events.Paused) {
		return ev.Type
	}
	if events.Kind(ev.Kind).AwaitsAnswer() {
		return countPausedAnswer
	}
	return countPausedRepair
}

func inputsFlags(tk tickets.Ticket, row InputsRow, median int) []string {
	has := func(prefix string) bool {
		for typ, n := range row.Events {
			if n > 0 && strings.HasPrefix(typ, prefix) {
				return true
			}
		}
		return false
	}
	flags := []string{}
	add := func(cond bool, f string) {
		if cond {
			flags = append(flags, f)
		}
	}
	class := schema.Ticket{Status: schema.Status(tk.Status), PauseReason: tk.PauseReason}.PausedClass()
	add(has(countPausedAnswer) || class == schema.PauseClassAnswer, flagPausedAnswer)
	add(has(countPausedRepair) || class == schema.PauseClassRepair, flagPausedRepair)
	add(has("recovery-"), flagRecovery)
	add(has(string(events.Deadlocked)), flagDeadlock)
	add(has(string(events.ConflictHit)), flagConflict)
	// Conflict sessions are listed apart, so any extra session here is a relaunch.
	add(len(row.Sessions) > 1, flagRelaunch)
	add(has(string(events.Nudged)), flagNudge)
	add(ticketspec.IsOverrun(row.WorkContext, row.ExpectedContext), flagOverrun)
	add(median > 0 && adjustedElapsed(row.ElapsedSeconds, row.RateLimitWaitSeconds, row.PauseWaitSeconds) > 2*median, flagSlow)
	add(tk.Status == string(schema.StatusDone) && !tk.Commitless && (row.ActualContext == 0 || row.ElapsedSeconds == 0), flagMetricsAbsent)
	add(len(row.FixTickets) > 0, flagFixTickets)
	add(row.Events[countHuh] > 0, flagHuh)
	return flags
}

// inputsSeverity ranks a flag set: paused or broken beats conflict beats
// overrun beats the rest.
func inputsSeverity(flags []string) int {
	sev := severityRest
	for _, f := range flags {
		switch f {
		case flagPausedAnswer, flagPausedRepair, flagRecovery, flagDeadlock:
			return severityPaused
		case flagConflict:
			sev = max(sev, severityConflict)
		case flagOverrun:
			sev = max(sev, severityOverrun)
		}
	}
	return sev
}

func adjustedElapsed(elapsed int, waits ...int) int {
	for _, w := range waits {
		elapsed -= w
	}
	return max(elapsed, 0)
}

// rateLimitWait is the time the ticket's measured session spent waiting out a
// usage limit. The measured session is the last of sessionIDs, the one the
// elapsed time is read from (session ids are appended as sessions start).
// A hold logs its sleeps on its resumed event; a hold cut off before that
// counts as the span to the next pause of the same session.
func rateLimitWait(sessionIDs []string, evs []runlog.Event) int {
	if len(sessionIDs) == 0 {
		return 0
	}
	session := sessionIDs[len(sessionIDs)-1]
	total := 0
	var open *runlog.Event
	for i, ev := range evs {
		if ev.AgentSession != session {
			continue
		}
		switch ev.Type {
		case string(events.PausedRateLimit):
			if open != nil {
				total += int(ev.Time.Sub(open.Time) / time.Second)
			}
			open = &evs[i]
		case string(events.Resumed):
			open = nil
			total += ev.WaitedSeconds
		}
	}
	return total
}

func medianInt(xs []int) int {
	if len(xs) == 0 {
		return 0
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	mid := len(s) / 2
	if len(s)%2 == 1 {
		return s[mid]
	}
	return (s[mid-1] + s[mid]) / 2
}

// runEvolveInputs prints the epic's flag table, as JSON when asked.
func runEvolveInputs(env evolveEnv, w io.Writer, arg string, asJSON bool) error {
	t, err := resolveEvolveTarget(env, arg)
	if err != nil {
		return err
	}
	evs, _, err := runlog.ReadEvents(filepath.Dir(t.epic.Path), t.name)
	if err != nil {
		return err
	}
	var merged map[string]bool
	if env.merged != nil {
		// An unreadable repo only costs the merged column.
		if merged, err = env.merged(t.project, t.epic); err != nil {
			merged = nil
		}
	}
	var recs []conversations.Record
	if t.epic.IsMap && env.convDir != "" {
		if recs, err = conversations.List(env.convDir); err != nil {
			return err
		}
		recs = slices.DeleteFunc(recs, func(r conversations.Record) bool { return r.Kind == conversations.KindSession })
	}
	table, err := buildInputsTable(t, metrics.SessionHomes{Claude: env.homeDir, Codex: env.codexHome}, evs, merged, recs)
	if err != nil {
		return err
	}
	checks, err := buildEpicChecks(env, t)
	if err != nil {
		return err
	}
	table.Slower, table.SlowerBaselineRuns, table.Flakes = checks.slower, checks.baselineRuns, checks.flakes
	table.FlakesNoTree = checks.flakesNoTree
	table.Launches = buildLaunchRows(evs)
	flagSlowLaunches(&table)
	table.LSP = buildLSPDigest(env.stateDir, lspEpics(env, t))
	if table.DigestDir, err = os.MkdirTemp(env.tempDir, "gx-evolve-digests-"); err != nil {
		return err
	}
	if err := writeDigests(env, t, table.DigestDir, &table); err != nil {
		return err
	}
	// The JSON is a machine contract, so the reminder stays out of it.
	if asJSON {
		return cmdbase.WriteJSON(w, table)
	}
	if err := printInputsTable(w, table, t.epic.IsMap); err != nil {
		return err
	}
	if err := printMapFlags(w, table); err != nil {
		return err
	}
	if err := printHuhClusters(w, table); err != nil {
		return err
	}
	if err := printWriterRefusals(w, table); err != nil {
		return err
	}
	if err := printEpicChecks(w, table); err != nil {
		return err
	}
	if err := printLaunchRows(w, table); err != nil {
		return err
	}
	if err := printLSPDigest(w, table.LSP); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "digests: %s\n", table.DigestDir); err != nil {
		return err
	}
	return evolveReminder(env, t.mode, w)
}

func printInputsTable(w io.Writer, table InputsTable, isMap bool) error {
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	grillingHeader := ""
	if isMap {
		grillingHeader = "ROUNDS\tWORDS\t"
	}
	fmt.Fprintf(tw, "ID\tTYPE\tPARENT\tSTATUS\tEXP\tACT\tWORK\tELAPSED\tCOST\tSESSIONS\tEVENTS\t%sFLAGS\tSEV\n", grillingHeader)
	for _, r := range table.Rows {
		work := strconv.Itoa(r.WorkContext)
		if r.WorkApprox {
			work = "~" + work
		}
		grilling := ""
		if isMap {
			grilling = fmt.Sprintf("%d\t%d\t", r.GrillingRounds, r.Words)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d\t%d\t%s\t%ds\t%.2f\t%s\t%s\t%s%s\t%d\n",
			r.ID, r.Type, dash(r.Parent), dash(r.Status), r.ExpectedContext, r.ActualContext, work,
			r.ElapsedSeconds, r.Cost, dash(strings.Join(r.Sessions, ",")),
			dash(formatEventCounts(r.Events)), grilling, dash(strings.Join(r.Flags, ",")), r.Severity)
	}
	return tw.Flush()
}

func dash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func formatEventCounts(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s=%d", k, m[k])
	}
	return strings.Join(parts, " ")
}

// defaultMerged reads the epic's Ralph-Loop-Ticket trailers off its branch.
// A renamed epic may have no folder branch, so its other branches are tried.
// A project with no repo reports nothing merged, not an error.
func defaultMerged(storePath string) func(project string, epic tickets.Epic) (map[string]bool, error) {
	return func(project string, epic tickets.Epic) (map[string]bool, error) {
		dir, err := tickets.ProjectDirByName(storePath, project)
		if err != nil {
			return nil, err
		}
		pf, err := config.ReadProjectFile(dir)
		if err != nil || pf.Repo == nil {
			return nil, err
		}
		repo, err := git.FindRepo(*pf.Repo)
		if err != nil {
			return nil, err
		}
		ref := epic.Name
		for _, b := range []string{epic.Name, epic.SliceBranch(), epic.Branch()} {
			if ticketgit.BranchExists(repo.Root, b) {
				ref = b
				break
			}
		}
		return merge.MergedTickets(repo.Root, ref, merge.EpicNames(epic))
	}
}

func newEvolveInputsCmd(env func() (evolveEnv, error)) *cobra.Command {
	var asJSON bool
	c := &cobra.Command{
		Use:   "inputs <epic> [--json]",
		Short: "print the epic's per-ticket flag table",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			e, err := env()
			if err != nil {
				return err
			}
			e.stderr = c.ErrOrStderr()
			return runEvolveInputs(e, c.OutOrStdout(), args[0], asJSON)
		},
	}
	c.Flags().BoolVar(&asJSON, "json", false, "emit structured JSON instead of a table")
	return c
}
