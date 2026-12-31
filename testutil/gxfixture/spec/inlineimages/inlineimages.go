// Package inlineimages is the inline-images scenario: chats and a ticket whose
// text names image files in demo's repo.
package inlineimages

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/sessions"
	"github.com/elentok/gx/testutil/agentfake"
	"github.com/elentok/gx/testutil/gxfixture/limitseed"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/transcript"
)

// Shapes are the --shape values; the first is the default.
var Shapes = []string{"default", "cases"}

const (
	project   = limitseed.Project
	designMap = project + ":picture-design"
)

// Scenario is the inline-images scenario in the given shape. The default shape
// is the chats the mock shows; cases holds every way a reply can name an image.
// The sessions are launched without a prompt, so the transcripts are all they say.
func Scenario(shape string) (spec.Scenario, bool) {
	if !slices.Contains(Shapes, shape) {
		return spec.Scenario{}, false
	}
	sc := spec.Scenario{Chat: true}
	names := []string{"one picture", "several pictures", "odd shapes", "no picture"}
	if shape == "cases" {
		names = []string{"naming forms", "picture design", "broken among good", "long"}
		sc.Epics = []spec.Epic{
			{Project: project, Name: "picture-design"},
			{Project: project, Name: "picture-ticket", Tickets: []spec.Ticket{{ID: "01", Slug: "match-the-picture", Opts: servertest.TicketOpts{
				Sections: "## What to build\n\nMake the settings page match `shots/settings-desktop.png`.\n",
			}}}},
		}
		sc.DesignSteps = map[string]string{designMap: string(tickets.StepResolveTickets)}
	}
	for _, name := range names {
		s := spec.SessionSpec{Project: project, Name: name}
		if name == "picture design" {
			s.Link = designMap
		}
		sc.Sessions = append(sc.Sessions, s)
	}
	if shape == "cases" {
		closed := addClosedChats(&sc)
		names = append(names, closed...)
		// Its transcript is seeded with the session, so write has none for it.
		sc.Sessions = append(sc.Sessions, spec.ReportsSession(
			"I added the header. It is in `shots/settings-desktop.png`.\n\n```\ncp shots/epics-desktop.png .\n```",
			"I checked the phone page. The result is in `shots/settings-phone.png`.",
		))
	}
	sc.PostStart = write(shape, names)
	return sc, true
}

// addClosedChats adds the two stopped chats and returns their names. The second
// has a worktree of its own, which is removed once its agent has exited.
func addClosedChats(sc *spec.Scenario) []string {
	// home is under the fixture's HOME, so the web shows the folder as ~/dev/….
	const gone = "home/dev/closed-gone"
	sc.GitSetup = func(git spec.Git, repo string) error {
		return git(repo, "worktree", "add", "-b", "closed-gone", filepath.Join(filepath.Dir(repo), gone))
	}
	stopped := spec.SessionSpec{Project: project, Name: "closed pictures", Finish: true}
	dropped := spec.SessionSpec{Project: project, Name: "closed gone folder", Finish: true, Dir: spec.RootToken + "/" + gone, DropDir: true}
	sc.Sessions = append(sc.Sessions, stopped, dropped)
	return []string{stopped.Name, dropped.Name}
}

// write makes the image files and each named session's transcript.
func write(shape string, names []string) func(output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
	return func(env output.PostStartEnv) (*output.WorktreeDiffOutput, error) {
		if err := writeImages(env, shape); err != nil {
			return nil, err
		}
		chats := defaultChats
		if shape == "cases" {
			chats = caseChats(env)
		}
		list, err := env.Sessions()
		if err != nil {
			return nil, err
		}
		written := 0
		for _, s := range list {
			chat, ok := chats[s.Name]
			if !ok {
				continue
			}
			meta, err := sessions.ReadMeta(filepath.Join(env.Root, "data", "gx", "sessions", s.ID))
			if err != nil {
				return nil, err
			}
			path := transcript.PathIn(filepath.Join(env.Root, "home"), meta.Dir, meta.ConversationID)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return nil, err
			}
			for _, m := range chat {
				if err := agentfake.AppendMessage(path, m.role, m.content); err != nil {
					return nil, err
				}
			}
			written++
		}
		if written != len(names) {
			return nil, fmt.Errorf("inline-images: wrote %d chats, want %d", written, len(names))
		}
		return nil, nil
	}
}
