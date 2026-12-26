package tickets

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/elentok/gx/check"
	"github.com/elentok/gx/cmd/ticketref"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/history"
	"github.com/elentok/gx/mockapprovals"
	"github.com/elentok/gx/ralphloop/metrics"
	"github.com/elentok/gx/ralphloop/worktree"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/candidates"
	"github.com/elentok/gx/tickets/mockresults"
	"github.com/elentok/gx/tickets/schema"
	"github.com/spf13/cobra"
)

// checkFinishedGuard refuses `--iteration-status finished` for a ticket whose
// iteration branch has commits unless `gx check` recorded a run of the
// worktree's current tree. The refusal is a plain error: it writes nothing and
// never pauses (ADR 0042). A ticket with no iteration branch or worktree, or a
// branch with no commits, skips the guard.
//
// Waived pre-existing failures are not printed here: the one-line note goes to
// *waivedNote so the caller prints it after the result line.
func checkFinishedGuard(dirs config.Dirs, c *cobra.Command, path string, getwd func() (string, error), waivedNote *string) error {
	if v, _ := c.Flags().GetString("iteration-status"); schema.IterationStatus(v) != schema.IterationStatusFinished {
		return nil
	}
	issuesDir := filepath.Dir(path)
	if filepath.Base(issuesDir) != "issues" {
		return nil
	}
	epicDir := filepath.Dir(issuesDir)
	epic := filepath.Base(epicDir)
	ticket, err := schema.ParseTicket(path)
	if err != nil {
		return nil
	}
	if raw, err := os.ReadFile(path); err == nil {
		if err := checkKnownRedOwned(path, schema.ParseBody(string(raw))); err != nil {
			return err
		}
		if err := checkNewestRedFirst(path, schema.ParseBody(string(raw))); err != nil {
			return err
		}
		if err := checkOverrunExplained(dirs, path, schema.ParseBody(string(raw)), ticket, getwd); err != nil {
			return err
		}
	}
	pf, err := config.ReadProjectFile(filepath.Dir(epicDir))
	if err != nil || pf.Repo == nil || *pf.Repo == "" {
		return nil
	}
	repo, err := git.FindRepo(*pf.Repo)
	if err != nil {
		return nil
	}
	worktrees, err := git.ListWorktrees(*repo)
	if err != nil {
		return nil
	}
	branch := worktree.IterationBranch(epic, string(ticket.ID))
	wt := history.WorktreePathForBranch(branch, worktrees)
	if raw, err := os.ReadFile(path); err == nil && ticket.Status != schema.StatusDone {
		addr, _ := tickets.AddressOfPath(path, string(ticket.ID))
		reason, _ := c.Flags().GetString("premise-rejected")
		cwd, err := getwd()
		if err != nil {
			return err
		}
		logs := ticketref.LogReader(dirs, cwd)
		removals, err := mockapprovals.LoadRemovals(epicDir, tickets.LoadEpicAt(epicDir).Tickets)
		if err != nil {
			return err
		}
		if msg := mockresults.Unsettled(filepath.Dir(epicDir), addr.String(), schema.ParseBody(string(raw)), wt, reason, mockapprovals.AcceptedApprover(path, logs), removals.Part); msg != "" {
			return fmt.Errorf("%s: %s", ticketref.TicketLabel(path), msg)
		}
	}
	if wt == "" {
		return nil
	}
	// Counted from HEAD: an agent may have detached it.
	base, err := git.MergeBase(wt, "HEAD", epic)
	if err != nil {
		return nil
	}
	if ahead, err := git.CommitsAhead(wt, base, "HEAD"); err != nil || ahead == 0 {
		return nil
	}

	tree, err := history.TreeID(wt)
	if err != nil {
		return fmt.Errorf("%s: reading the tree of %s: %w", ticketref.TicketLabel(path), wt, err)
	}
	dataDir, err := dirs.DataDir()
	if err != nil {
		return err
	}
	project, err := check.ResolveProject(dirs, wt)
	if err != nil {
		return fmt.Errorf("%s: cannot resolve the project of %s, so its `gx check` records cannot be read: %w", ticketref.TicketLabel(path), wt, err)
	}
	recs, err := check.ReadRecords(dataDir, project)
	if err != nil {
		return err
	}
	recs0 := recs
	recs = slices.DeleteFunc(check.FilterRecords(recs, branch, tree), func(r check.Record) bool {
		return r.KindFilter != ""
	})

	addrs := splitAddrs(c, "check-failures")

	// A skip ("no applicable checks") is the result of committing after a
	// failed run: it must not replace the failure, so it only counts when no
	// run of this tree failed.
	var failing *check.Record
	skipped := false
	for i := range recs {
		switch recs[i].Exit {
		case check.ExitPass:
			return nil
		case check.ExitNone:
			skipped = true
		case check.ExitFail:
			failing = &recs[i]
		}
	}
	if failing == nil && skipped {
		return nil
	}
	label := ticketref.TicketLabel(path)
	if failing == nil {
		hint := staleRunHint(recs0, branch)
		if other := check.PassingElsewhere(dataDir, project, branch, tree); other != "" {
			hint += fmt.Sprintf(" (%s holds a passing run of this tree under another project name, which does not count)", other)
		}
		return fmt.Errorf("%s: no passing `gx check` run for the current tree of %s in %s%s; run `gx check` first (--check-failures and --known-failures only waive the failures of a recorded failed run)", label, branch, check.RecordPath(dataDir, project), hint)
	}

	// No waiver or follow-up covers tests that never ran on this tree.
	if slices.ContainsFunc(failing.Kinds, func(k check.KindRecord) bool { return k.SkipReason == check.SkipGuardsFailed }) {
		return fmt.Errorf("%s: the last failed `gx check` run of %s skipped the tests because guards failed, so no test ran on this tree; fix the guards, or if they are red for a reason this ticket does not own, run `gx check --tests-on-red-guards` (add `--since <ref>` if you used it)", label, branch)
	}

	// Tests already red on the base are waived: a ticket claimed on a red tree
	// can still finish. Only a failure the base did not have needs a follow-up.
	failedNow := append(failedTests(*failing), namelessFailedKinds(*failing)...)
	baseTree, err := git.RevParse(wt, base+"^{tree}")
	if err != nil {
		return fmt.Errorf("%s: reading the tree of base commit %s: %w", label, base, err)
	}
	preexisting := baselineFailures(recs0, baseTree)
	var fresh, waived []string
	for _, n := range failedNow {
		if slices.Contains(preexisting, n) {
			waived = append(waived, n)
		} else {
			fresh = append(fresh, n)
		}
	}
	if len(waived) > 0 {
		*waivedNote = fmt.Sprintf("%d pre-existing failure(s) red on the base, waived; the check log lists them: %s", len(waived), waivedLogs(*failing, waived))
	}
	if len(failedNow) > 0 && len(fresh) == 0 {
		return nil
	}

	// A known failure covers the whole failing set: one follow-up that tracks
	// a pre-existing breakage (e.g. a broken test family) waives the one-per-test
	// count, so a suite that is red on the base does not block every ticket.
	known := splitAddrs(c, "known-failures")
	need := max(1, len(fresh))
	if len(known) > 0 {
		addrs, need = known, len(known)
	}
	if len(addrs) == 0 {
		return tooFewFollowUps(label, epicDir, *failing, need, 0)
	}
	cwd, err := getwd()
	if err != nil {
		return err
	}
	// The addresses are resolved before they are counted: a ticket made from
	// several follow-ups stands for each of them that names a fresh failure.
	found, units, resolveErr := resolveAll(dirs, cwd, filepath.Dir(epicDir), label, addrs, fresh)
	slices.Sort(units)
	got := len(slices.Compact(units))
	// A resolve error wins over a short count only when enough addresses were given.
	if len(known) == 0 && got < need && (resolveErr == nil || len(addrs) < need) {
		return tooFewFollowUps(label, epicDir, *failing, need, got)
	}
	if resolveErr != nil {
		return resolveErr
	}
	var uncovered []string
	for _, n := range fresh {
		if !slices.ContainsFunc(found, func(t tickets.Ticket) bool { _, ok := namesFailure(t, n); return ok }) {
			uncovered = append(uncovered, n)
		}
	}
	if len(uncovered) > 0 {
		return fmt.Errorf("%s: the given follow-ups do not name these failing tests in their title or Problem section: %s%s", label, strings.Join(uncovered, ", "), knownFlakeHint(epicDir, uncovered))
	}
	return nil
}

func tooFewFollowUps(label, epicDir string, failing check.Record, need, got int) error {
	hint := ""
	if need > 1 {
		hint = "; if they are already red on the base, file one follow-up for the family and pass --known-failures <addr> instead"
	}
	hint += knownFlakeHint(epicDir, failedTests(failing))
	return fmt.Errorf("%s: the last `gx check` run failed %d test(s); pass --check-failures with at least %d follow-up address(es), got %d%s", label, need, need, got, hint)
}

// resolveAll resolves every address. A failed one counts as its own unit and
// only the first error is kept.
func resolveAll(dirs config.Dirs, cwd, projectDir, label string, addrs, fresh []string) (found []tickets.Ticket, units []string, resolveErr error) {
	made := candidates.MadeIn(projectDir)
	for _, a := range addrs {
		cover, keys, err := resolveGiven(dirs, cwd, projectDir, a, fresh, made)
		if err != nil {
			resolveErr = cmp.Or(resolveErr, fmt.Errorf("%s: --check-failures %s: %w", label, a, err))
			units = append(units, "addr:"+a)
			continue
		}
		found = append(found, cover...)
		units = append(units, keys...)
	}
	return found, units, resolveErr
}

// waivedLogs lists the logs of the failing kinds that hold a waived failure: a
// waived test name, or the kind's own name when it recorded no test names.
func waivedLogs(r check.Record, waived []string) string {
	isWaived := func(n string) bool { return slices.Contains(waived, n) }
	var logs []string
	for _, k := range r.Kinds {
		if k.Status != check.StatusFail || k.Log == "" || slices.Contains(logs, k.Log) {
			continue
		}
		if slices.ContainsFunc(k.Failed, isWaived) || (len(k.Failed) == 0 && isWaived(k.Kind)) {
			logs = append(logs, k.Log)
		}
	}
	if len(logs) == 0 {
		return "(no log recorded)"
	}
	return strings.Join(logs, ", ")
}

var followUpAddrRe = regexp.MustCompile(`[^\s:/]+:[^\s:/]+/\d+[[:alpha:]]?\d*`)

// checkKnownRedOwned refuses a "known red" line in `## Spec deviations` that
// cites no follow-up address: a red test that is not the ticket's needs an owner.
func checkKnownRedOwned(path, body string) error {
	for line := range strings.SplitSeq(schema.Section(body, schema.SpecDeviationsHeading), "\n") {
		if strings.Contains(strings.ToLower(line), "known red") && !followUpAddrRe.MatchString(line) {
			return fmt.Errorf("%s: a \"known red\" line in Spec deviations names no follow-up: %q; search `gx tickets follow-up search`, file one if none exists, and write its address (project:epic/ID) on that line", ticketref.TicketLabel(path), strings.TrimSpace(line))
		}
	}
	return nil
}

// checkNewestRedFirst refuses finishing when the newest agent entry of `## Iteration
// summaries` has no valid `Red-first` bullet. A ticket with no agent entry
// passes: a missing summary never blocks finishing.
func checkNewestRedFirst(path, body string) error {
	s, ok := newestAgentSummary(body)
	if !ok {
		return nil
	}
	label := ticketref.TicketLabel(path)
	if s.RedFirst == "" {
		return fmt.Errorf("%s: the newest iteration summary has no `Red-first` bullet; add an entry with `gx tickets summary add` whose `--red-first` is %s", label, redFirstForms)
	}
	if err := checkRedFirstRule(s.RedFirst, body); err != nil {
		return fmt.Errorf("%s: the newest iteration summary has an invalid `Red-first` %q: %w; add a new entry with `gx tickets summary add`", label, s.RedFirst, err)
	}
	return nil
}

// checkOverrunExplained refuses finishing a run far over its context budget
// whose newest agent summary has no Overrun cause: the retro would lose what
// cost the tokens. `Went wrong` is not read, as it can name other problems.
// Whatever cannot be measured passes.
func checkOverrunExplained(dirs config.Dirs, path, body string, ticket schema.Ticket, getwd func() (string, error)) error {
	s, ok := newestAgentSummary(body)
	if !ok || checkOverrunValue(s.Overrun) == nil {
		return nil
	}
	// Either may be unknown; the sessions it locates then go unmeasured.
	home, _ := dirs.Home()
	cwd, _ := getwd()
	homes := metrics.SessionHomes{Claude: home, Codex: dirs.CodexHome()}
	o, over := metrics.LiveOverrun(homes, cwd, ticket.SessionIDs, ticket.ExpectedContextWindow)
	if !over {
		return nil
	}
	label := ticketref.TicketLabel(path)
	addr := label
	if a, ok := tickets.AddressOfPath(path, string(ticket.ID)); ok {
		addr = a.String()
	}
	return fmt.Errorf("%s: context overrun: %s, but the newest iteration summary names no cause; `--overrun` must name what cost the extra tokens: `gx tickets summary add %s --did '...' --went-wrong '...' --decisions '...' --left '...' --red-first '...' --overrun '...'`", label, o, addr)
}

func newestAgentSummary(body string) (schema.IterationSummary, bool) {
	for _, s := range slices.Backward(schema.ParseIterationSummaries(body)) {
		if s.Label == "agent" {
			return s, true
		}
	}
	return schema.IterationSummary{}, false
}

var (
	vitestNameRe = regexp.MustCompile(`^(.+?\.test\.tsx?)\.(.+)$`)
	// Groups: the package, empty when the name has none, and the test without its
	// subtests. An import path holds dots and slashes, so a name must be split
	// here before anything cuts it at a "/".
	goBareNameRe = regexp.MustCompile(`^((?:Test|Fuzz|Example)[\pL\pN_]*)(?:/.*)?$`)
	goPkgNameRe  = regexp.MustCompile(`^(.+?)\.((?:Test|Fuzz|Example)[\pL\pN_]*)(?:/.*)?$`)
)

// namesFailure returns the text by which a follow-up's title or Problem section
// names the failing test.
func namesFailure(t tickets.Ticket, name string) (string, bool) {
	haystack := t.Title + "\n" + schema.Section(t.Body, "Problem")
	needles, contains := []string{name}, strings.Contains
	if m := vitestNameRe.FindStringSubmatch(name); m != nil {
		needles = append(needles, path.Base(m[1])+"."+m[2])
	} else if m := goBareNameRe.FindStringSubmatch(name); m != nil {
		needles, contains = append(needles, m[1]), containsGoName
	} else if m := goPkgNameRe.FindStringSubmatch(name); m != nil {
		pkg, test := m[1], m[2]
		needles, contains = append(needles, pkg+"."+test, path.Base(pkg)+"."+test), containsGoName
	}
	for _, n := range needles {
		if contains(haystack, n) {
			return n, true
		}
	}
	return "", false
}

// containsGoName reports whether haystack holds needle as a whole name, so that
// TestFooBar does not cover TestFoo, nor testserver.TestX cover server.TestX.
func containsGoName(haystack, needle string) bool {
	return regexp.MustCompile(`(?:^|[^\pL\pN_])` + regexp.QuoteMeta(needle) + `(?:$|[^\pL\pN_])`).MatchString(haystack)
}

// staleRunHint explains a refusal when the branch has full-run records for
// other trees: a pass for an older tree means a later commit made it stale,
// and a skip as the latest record means the agent must pass --commitless false.
func staleRunHint(recs []check.Record, branch string) string {
	var branchRecs []check.Record
	for _, r := range check.FilterRecords(recs, branch, "") {
		if r.KindFilter == "" {
			branchRecs = append(branchRecs, r)
		}
	}
	if len(branchRecs) == 0 {
		return ""
	}
	hint := ""
	for _, r := range slices.Backward(branchRecs) {
		if r.Exit == check.ExitPass {
			tree := r.TreeID
			if len(tree) > 7 {
				tree = tree[:7]
			}
			hint = fmt.Sprintf(" (the passing run of tree %s at %s is stale: a new commit changed the tree; rerun `gx check`)", tree, r.Time)
			break
		}
	}
	if branchRecs[len(branchRecs)-1].Exit == check.ExitNone {
		hint += " (the last `gx check` skipped with no applicable checks; pass --commitless false)"
	}
	return hint
}

// baselineFailures is the failing set of the latest full failed `gx check`
// run of the base commit's tree: what was already red before the ticket. The
// record's head does not count, since a run with uncommitted work has the base
// as its head until the first commit.
func baselineFailures(recs []check.Record, baseTree string) []string {
	for _, r := range slices.Backward(recs) {
		if r.TreeID == baseTree && r.Exit == check.ExitFail && r.KindFilter == "" {
			return append(failedTests(r), namelessFailedKinds(r)...)
		}
	}
	return nil
}

// knownFlakeHint names the open follow-ups that name a failed test (see
// namesFailure), so an agent passes the address instead of re-diagnosing a
// failure that is already filed.
func knownFlakeHint(epicDir string, failed []string) string {
	projectDir := filepath.Dir(epicDir)
	epic := tickets.LoadEpic(projectDir, tickets.FollowUpsEpic)
	var b strings.Builder
	for _, name := range failed {
		for _, t := range epic.Tickets {
			if t.IsDone() || t.IsCancelled() {
				continue
			}
			if matched, ok := namesFailure(t, name); ok {
				a := tickets.Address{Project: filepath.Base(projectDir), Epic: tickets.FollowUpsEpic, ID: t.Identifier}
				fmt.Fprintf(&b, "\nknown flake: %s (%s) matched %q", a, name, matched)
			}
		}
		// A ready ticket has no Problem section: its promoted follow-up has.
		for _, m := range candidates.MadeIn(projectDir) {
			if matched, ok := namesFailure(m.FollowUp, name); ok {
				fmt.Fprintf(&b, "\nknown flake: %s (%s) matched %q", m.Address, name, matched)
			}
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return b.String() + "\nrerun `gx check` once, then pass the address via --check-failures (or --known-failures for a family red on the base)"
}

// resolveGiven resolves one address passed to --check-failures into the tickets
// whose title or Problem may name a failing test, and the distinct follow-ups
// it stands for (the count of --check-failures). A promoted follow-up's
// original address stands for that follow-up only. The address of the unbuilt
// ticket made from follow-ups stands for each of them that names a fresh
// failure, and at least once; the ticket itself covers too.
func resolveGiven(dirs config.Dirs, cwd, projectDir, addr string, fresh []string, made []candidates.Made) ([]tickets.Ticket, []string, error) {
	ta, t, err := ticketref.FindTicket(dirs, cwd, addr)
	ae := (*tickets.AddressError)(nil)
	ambiguous := errors.As(err, &ae) && ae.Code == tickets.CodeAmbiguousOriginal
	if err != nil && !ambiguous {
		return nil, nil, err
	}
	if err == nil && filepath.Base(filepath.Dir(filepath.Dir(t.FilePath()))) == tickets.FollowUpsEpic {
		return []tickets.Ticket{t}, []string{ta.String()}, nil
	}
	// A promoted follow-up's original address resolves to its unbuilt ticket,
	// which has no Problem section, or is ambiguous when that ticket is done but
	// unmerged.
	if asked, perr := tickets.ParseAddress(addr, tickets.AddressContext{Project: tickets.ProjectName(projectDir)}); perr == nil {
		for _, m := range made {
			if m.Origin == asked {
				return []tickets.Ticket{m.FollowUp}, []string{m.Origin.String()}, nil
			}
		}
	}
	if ambiguous {
		return nil, nil, err
	}
	cover := []tickets.Ticket{t}
	var keys []string
	for _, m := range made {
		if m.Address.String() != ta.String() {
			continue
		}
		cover = append(cover, m.FollowUp)
		if slices.ContainsFunc(fresh, func(n string) bool { _, ok := namesFailure(m.FollowUp, n); return ok }) {
			keys = append(keys, m.Origin.String())
		}
	}
	if len(keys) == 0 {
		keys = []string{ta.String()}
	}
	return cover, keys, nil
}

// splitAddrs reads a comma-separated address flag, trimmed and de-duplicated.
func splitAddrs(c *cobra.Command, flag string) []string {
	v, _ := c.Flags().GetString(flag)
	var addrs []string
	for _, a := range strings.Split(v, ",") {
		if a = strings.TrimSpace(a); a != "" && !slices.Contains(addrs, a) {
			addrs = append(addrs, a)
		}
	}
	return addrs
}

// namelessFailedKinds names the check kinds that failed without recording test
// names (lint, for example), so the guard can compare them by kind.
func namelessFailedKinds(r check.Record) []string {
	var kinds []string
	for _, k := range r.Kinds {
		if k.Status == check.StatusFail && len(k.Failed) == 0 && !slices.Contains(kinds, k.Kind) {
			kinds = append(kinds, k.Kind)
		}
	}
	return kinds
}

func failedTests(r check.Record) []string {
	var names []string
	for _, k := range r.Kinds {
		for _, n := range k.Failed {
			if !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
	}
	return names
}
