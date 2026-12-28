package catalog

import (
	"path/filepath"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/closedchatsseed"
	"github.com/elentok/gx/testutil/gxfixture/spec"
)

func init() { Scenarios["closed-chats"] = closedChatsScenario() }

// The other projects of the closed-chats scenario. "old-site", the project of
// one removed chat, is not registered.
const (
	closedWebsite  = "website"
	closedDotfiles = "dotfiles"
)

// closedWorkspace holds the stopped chats and is not the active one, so the
// sidebar matches mixed.
const closedWorkspace = "closed chats"

// closedChatsScenario is mixed plus six closed chats, newest first: two stopped
// Codex chats (sessions that exited) and four removed Claude chats (records).
func closedChatsScenario() scenario {
	const day = 24 * time.Hour
	person, agent := closedchatsseed.Person, closedchatsseed.Agent
	// home is under the fixture's HOME, so the web shows these folders as ~/dev/….
	home := spec.RootToken + "/home/dev/"

	sc := Scenarios["mixed"]
	sc.Projects = []string{closedWebsite, closedDotfiles}
	sc.OwnRepos = []string{closedWebsite, closedDotfiles}
	// The worker config is committed, so the dotfiles worktrees carry it.
	sc.AgentRepos = []string{closedDotfiles}
	// demo and dotfiles have a main worktree, the folder picker's preselected row.
	sc.GitSetup = func(git spec.Git, repo string) error {
		return mainWorktree(git, repo, "demo")
	}
	sc.OwnGitSetup = map[string]func(spec.Git, string) error{
		closedDotfiles: func(git spec.Git, repo string) error {
			if err := mainWorktree(git, repo, closedDotfiles); err != nil {
				return err
			}
			return git(repo, "worktree", "add", "-b", "fish-prompt", filepath.Join(filepath.Dir(repo), "home", "dev", closedDotfiles, "fish-prompt"))
		},
	}
	sc.Chat, sc.Codex = true, true
	sc.Steps = [][]string{{"server", "workspaces", "create", closedWorkspace}}
	sc.Sessions = []spec.SessionSpec{
		{
			Project: project, Harness: "codex", Name: "Why is the disk strip flickering?",
			Prompt: "Why is the disk strip flickering?", Read: true, Finish: true, Workspace: closedWorkspace, ExitedAgo: 3 * time.Hour,
			Turns: []closedchatsseed.Turn{
				person(3*time.Hour+time.Minute, "Why is the disk strip flickering?"),
				agent(3*time.Hour, "The strip repaints on every health tick. Comparing the old cookie value stops it."),
			},
		},
		{
			Project: closedDotfiles, Harness: "codex", Name: "Try the new fish prompt", Dir: home + closedDotfiles + "/fish-prompt",
			Prompt: "Try the new fish prompt", Read: true, Finish: true, Workspace: closedWorkspace, ExitedAgo: 7 * day, DropDir: true,
			Turns: []closedchatsseed.Turn{
				person(7*day+time.Minute, "Try the new fish prompt."),
				agent(7*day, "The prompt now shows the branch and the exit code of the last command."),
			},
		},
		// The chat the Remove dialog names. It is live, so Closed chats does not
		// list it, and actionable, so the Jump palette shows it from the default
		// workspace without typing: the mock check can only click.
		{Project: project, Name: "fix-login", Prompt: "Fix the login page", Read: true, Workspace: closedWorkspace, Actionable: "Confirm the cookie expiry"},
	}
	sc.RemovedChats = []closedchatsseed.Removed{
		{
			ID: "c105ed00-0000-4000-8000-000000000001", Project: project, Name: "Fix the login redirect loop",
			Dir: home + "demo/fix-login", ClosedAgo: 20 * time.Minute,
			Conversations: [][]closedchatsseed.Turn{
				{
					person(day+5*time.Hour, "The login page keeps sending me back to itself. Find out why."),
					agent(day+5*time.Hour-20*time.Second, "I will follow the redirect from the sign-in form. First I read the session middleware."),
					agent(day+5*time.Hour-3*time.Minute, "Found the cause.\n\nThe session cookie expires before the redirect, so the page bounces back to sign-in.\n\nTwo ways to fix it:\n\n- Set the expiry **when the cookie is made**.\n- Refresh it on every request."),
					person(day+5*time.Hour-5*time.Minute, "Set the expiry when it is made. Add a test."),
					agent(day+5*time.Hour-10*time.Minute, "Done. The test fails without the fix."),
				},
				{
					person(22*time.Minute, "Also write the changelog line."),
					agent(21*time.Minute, "Added: Sign-in no longer loops when the cookie is new."),
				},
			},
		},
		{
			ID: "c105ed00-0000-4000-8000-000000000003", Project: closedWebsite, Name: "Plan the newsletter archive page",
			Dir: spec.RootToken + "/" + closedWebsite + "-repo", ClosedAgo: day,
			Conversations: [][]closedchatsseed.Turn{{
				person(day+10*time.Minute, "Plan an archive page for the newsletter."),
				agent(day+5*time.Minute, "A page per year, newest first, with a short summary for each issue."),
			}},
		},
		{
			ID: "c105ed00-0000-4000-8000-000000000004", Project: closedDotfiles, Name: "gx-1",
			Dir: spec.RootToken + "/" + closedDotfiles + "-repo", ClosedAgo: 2 * day,
			Conversations: [][]closedchatsseed.Turn{nil},
		},
		{
			ID: "c105ed00-0000-4000-8000-000000000005", Project: "old-site", Name: "Rename the theme tokens",
			Dir: home + "old-site", ClosedAgo: 5 * day,
			Conversations: [][]closedchatsseed.Turn{{
				person(5*day+10*time.Minute, "Rename the surface tokens of the theme."),
				agent(5*day+5*time.Minute, "I renamed the surface tokens and updated the three places that read them."),
			}},
		},
	}
	return sc
}

// mainWorktree moves repo's checkout off main and checks main out in the
// project's folder under the fixture's HOME.
func mainWorktree(git spec.Git, repo, name string) error {
	if err := git(repo, "checkout", "-b", "base"); err != nil {
		return err
	}
	return git(repo, "worktree", "add", filepath.Join(filepath.Dir(repo), "home", "dev", name, "main"), "main")
}
