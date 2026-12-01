package judges

import (
	"cmp"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/elentok/gx/config"
	"github.com/elentok/gx/git"
	wirejudges "github.com/elentok/gx/server/wire/judges"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

const (
	defaultCommits = 20
	maxCommits     = 50
	cutLine        = "\n[cut, narrow the paths]"
)

// commitHash is all a Judge may name a commit by: no ref, range or option.
var commitHash = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// History reads the git history behind the commit the Judge's follow-up stores.
func (j *Judges) History(req wirejudges.HistoryRequest) (wirejudges.History, error) {
	var none wirejudges.History
	rec, followUp, pf, ok, err := j.project(req.Judge)
	if err != nil {
		return none, err
	}
	if !ok {
		return none.Refuse(wirejudges.ReasonUnknownJudge, unknownJudge(req.Judge)), nil
	}
	if noGit(pf) {
		return none.Refuse(wirejudges.ReasonNoGit, followUp.Project+" is a project without git"), nil
	}
	found, err := j.locate(followUp)
	if err != nil {
		return none, err
	}
	ticket, err := schema.ParseTicket(found.Ticket.FilePath())
	if err != nil {
		return none, err
	}
	if !commitHash.MatchString(ticket.JudgeCommit) {
		return none.Refuse(wirejudges.ReasonNoCommit, rec.FollowUp+" stores no commit to read the history of"), nil
	}
	if req.Commit != "" && !commitHash.MatchString(req.Commit) {
		return none.Refuse(wirejudges.ReasonBadCommit, "commit must be a hex hash"), nil
	}
	if i := slices.IndexFunc(req.Paths, leavesCheckout); i >= 0 {
		return none.Refuse(wirejudges.ReasonBadPath,
			fmt.Sprintf("path %q: paths must be relative to the checkout", req.Paths[i])), nil
	}
	text, err := git.PinnedHistory(*pf.Repo, git.HistoryQuery{
		Tip: ticket.JudgeCommit, Commit: req.Commit, Paths: req.Paths, Patch: req.Patch,
		Limit: min(max(cmp.Or(req.Limit, defaultCommits), 1), maxCommits),
	})
	if errors.Is(err, git.ErrOutsideHistory) {
		return none.Refuse(wirejudges.ReasonBadCommit, "commit "+req.Commit+" is not in this checkout's history"), nil
	}
	if err != nil {
		return none.Refuse(wirejudges.ReasonHistoryFailed, err.Error()), nil
	}
	return wirejudges.History{Text: cut(cmp.Or(text, "no commits"))}, nil
}

// project loads the Judge's record, its follow-up's address and that project's
// file. ok is false when there is no such Judge.
func (j *Judges) project(judge string) (rec record, followUp tickets.Address, pf config.ProjectFile, ok bool, err error) {
	rec, ok, err = j.saved(judge)
	if err != nil || !ok {
		return
	}
	followUp, err = tickets.ParseAddress(rec.FollowUp, tickets.AddressContext{})
	if err != nil {
		return
	}
	dir, err := j.d.Projects.Dir(followUp.Project)
	if err != nil {
		return
	}
	pf, err = j.d.Projects.ProjectFile(dir)
	return
}

// saved loads the Judge's record without building its assignment.
func (j *Judges) saved(judge string) (record, bool, error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.load(judge)
}

// leavesCheckout reports a path that is not a plain relative one: git reads a
// leading "-" as an option and ":" as pathspec magic.
func leavesCheckout(path string) bool {
	return path == "" || strings.ContainsRune("-:/", rune(path[0])) ||
		slices.Contains(strings.Split(path, "/"), "..")
}

// cut keeps at most HistoryLimit bytes of text, ending between two characters,
// and says when it dropped the rest.
func cut(text string) string {
	if len(text) <= wirejudges.HistoryLimit {
		return text
	}
	end := wirejudges.HistoryLimit
	for end > wirejudges.HistoryLimit-utf8.UTFMax && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + cutLine
}
