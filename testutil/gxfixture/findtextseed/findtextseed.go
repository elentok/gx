// Package findtextseed is the data of the scenarios the Find text window is
// checked on.
package findtextseed

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/closedchatsseed"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

const (
	project = limitseed.Project
	docs    = "docs"
	bulk    = "bulk-import"
)

// The list puts the newest item first, so each item's file gets an age. The chat
// has none: its files are written at the seed, so it leads the text matches.
var ages = map[string]time.Duration{
	project + "/retry-failed-uploads/ticket.md":        time.Hour,
	project + "/sync-page/issues/01-retry-button.md":   2 * time.Hour,
	project + "/offline-mode/ticket.md":                3 * time.Hour,
	project + "/sync-engine/ticket.md":                 5 * time.Hour,
	project + "/follow-ups/issues/01-uploads-stall.md": 6 * time.Hour,
}

const (
	chatDraftAge = 4 * time.Hour
	// bulkAge puts the many matches below every item of Scenario.
	bulkAge = 24 * time.Hour
)

// Scenario holds one open item of each kind that the Find text mock lists for
// the word "retry": two title matches and five text matches.
func Scenario() spec.Scenario {
	mapMeta := "status: open\nkind: map\ndesign_step: resolve-tickets\n"
	return spec.Scenario{
		OwnRepos: []string{docs},
		Epics: []spec.Epic{
			// The chat draft's project needs a ticket store folder.
			{Project: docs, Name: "docs-notes", Tickets: []spec.Ticket{{ID: "01", Slug: "first"}}},
			{Project: project, Name: "retry-failed-uploads"},
			{Project: project, Name: "offline-mode"},
			{Project: project, Name: "sync-engine"},
			{Project: project, Name: "sync-page", Tickets: []spec.Ticket{
				{ID: "01", Slug: "retry-button", Opts: servertest.TicketOpts{Title: "Add a retry button to the sync page"}},
			}},
			{Project: project, Name: "follow-ups", Tickets: []spec.Ticket{
				{ID: "01", Slug: "uploads-stall", Opts: servertest.TicketOpts{
					Title: "Uploads stall on a slow network", Status: "draft", Category: "bug",
					Result: "Seen twice: the upload never starts its retry after a timeout.",
				}},
			}},
		},
		EpicMeta: map[string]string{
			project + ":retry-failed-uploads": mapMeta,
			project + ":offline-mode":         mapMeta,
			project + ":sync-engine":          "status: open\nkind: initiative\n",
		},
		EpicBody: map[string]string{
			project + ":retry-failed-uploads": "## Destination\n\nA failed upload starts again by itself.\n",
			project + ":offline-mode":         "## Destination\n\nThe queue should retry with a longer wait after each failed send.\n",
			project + ":sync-engine":          "## Destination\n\nA dropped connection resumes where it stopped, with no manual retry.\n",
		},
		Chat: true, Codex: true,
		ChatDrafts: []spec.ChatDraft{{
			Project: docs, Harness: "claude", Model: spec.StrongestModel, Effort: "high", Folder: "source",
			// Without a name the label is the brief's first words, which hold "retry".
			Name:  "Untitled chat",
			Brief: "Explain when gx will retry a failed check and when it stops.",
		}},
		Sessions: []spec.SessionSpec{{
			Project: project, Harness: "codex", Name: "Flaky login test", Prompt: "Fix the flaky login test",
			Read: true, Finish: true, ExitedAgo: time.Hour,
			Turns: []closedchatsseed.Turn{
				closedchatsseed.Person(time.Hour+time.Minute, "Fix the flaky login test."),
				closedchatsseed.Agent(time.Hour, "I added one retry around the token refresh, and the test passed 50 times in a row."),
			},
		}},
		PostStart: func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
			return nil, setAges(env, ages)
		},
	}
}

// ManyScenario adds 121 matching tickets, so a search for "retry" has more
// results than the list shows.
func ManyScenario() spec.Scenario {
	s := Scenario()
	tickets := make([]spec.Ticket, 121)
	bulkAges := map[string]time.Duration{}
	for i := range tickets {
		id := fmt.Sprintf("%02d", i+1)
		slug := "import-" + id
		tickets[i] = spec.Ticket{ID: id, Slug: slug, Opts: servertest.TicketOpts{
			Title: "Import batch " + id, Result: "The import needs one retry.",
		}}
		bulkAges[project+"/"+bulk+"/issues/"+id+"-"+slug+".md"] = bulkAge
	}
	s.Epics = append(s.Epics, spec.Epic{Project: project, Name: bulk, Tickets: tickets})
	base := s.PostStart
	s.PostStart = func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
		if _, err := base(env); err != nil {
			return nil, err
		}
		return nil, setAges(env, bulkAges)
	}
	return s
}

// setAges moves the file times into the past: the store files of byPath and the
// records of the chat drafts.
func setAges(env output.PostStartEnv, byPath map[string]time.Duration) error {
	now := time.Now()
	set := func(path string, age time.Duration) error {
		return os.Chtimes(path, now.Add(-age), now.Add(-age))
	}
	for rel, age := range byPath {
		if err := set(filepath.Join(env.Store, filepath.FromSlash(rel)), age); err != nil {
			return err
		}
	}
	store := chatdrafts.New(env.StateDir)
	drafts, err := store.List()
	if err != nil {
		return err
	}
	for _, d := range drafts {
		if err := set(store.File(d.ID), chatDraftAge); err != nil {
			return err
		}
	}
	return nil
}
