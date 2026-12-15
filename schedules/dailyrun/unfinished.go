package dailyrun

import (
	"cmp"
	"fmt"
	"os"
	"path/filepath"
)

// Ending is how a daily run ended without a result; it is a word of the
// ticket and of its dedupe key.
type Ending string

const (
	TimedOut    Ending = "timed out"
	Interrupted Ending = "interrupted"
)

// slug is the ticket slug of the ending.
func (e Ending) slug() string {
	switch e {
	case TimedOut:
		return "daily-run-timed-out"
	case Interrupted:
		return "daily-run-interrupted"
	}
	return "daily-run-"
}

func treePath(stateDir, project, slug string) string {
	return filepath.Join(stateDir, "schedules", "daily-tree", project+"--"+slug)
}

// RemoveTree deletes the run's throwaway worktree. The verb removes it itself
// when it gets SIGTERM; the server calls this too, for a child that was
// killed or never got to. top is the project checkout, empty when unknown.
func RemoveTree(top, stateDir, project, slug string) {
	tree := treePath(stateDir, project, slug)
	if top == "" {
		_ = os.RemoveAll(tree)
		return
	}
	removeTree(top, tree)
}

// UnfinishedKey is the dedupe key of a run that ended with word: the Schedule
// plus the word, so a timeout and an interruption are two tickets.
func UnfinishedKey(schedule string, word Ending) string { return schedule + "|" + string(word) }

// BuildUnfinishedTicket builds the ticket of a run that ended with word. It
// lists no failing tests; epics is the section of epics merged since green.
func BuildUnfinishedTicket(schedule string, word Ending, output, epics string) HealthTicket {
	t := HealthTicket{Label: string(word), Key: UnfinishedKey(schedule, word), Slug: word.slug()}
	t.Title = fmt.Sprintf("Daily run %s (%s)", word, schedule)
	t.Problem = fmt.Sprintf("The daily run of Schedule %s %s before it had a result. No tests are listed: none ran to the end.\n\n- Output of the run: %s\n\n%s",
		schedule, word, cmp.Or(output, "not saved"), epics)
	return t
}

// UnfinishedNote is the paragraph a repeat of the ticket adds.
func UnfinishedNote(word Ending, day string) string {
	return fmt.Sprintf("The daily run %s again on %s.", word, day)
}
