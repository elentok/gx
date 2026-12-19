package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/elentok/gx/agentrunner"
	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cli/confirm"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/serverctl"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/cpuwatch"
	"github.com/elentok/gx/git"
	"github.com/elentok/gx/git/stage"
	"github.com/elentok/gx/server/health"
	"github.com/elentok/gx/server/socketpath"
	"github.com/elentok/gx/tickets/ticketgit"
	"github.com/elentok/gx/ui"
	"github.com/elentok/gx/ui/app"
	"github.com/elentok/gx/ui/nav"
	"github.com/elentok/gx/ui/program"
	"github.com/elentok/gx/ui/uisettings"

	tea "charm.land/bubbletea/v2"
)

func runWorktrees(dirs config.Dirs, _ string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	// A trunk error still returns a repo; the worktrees view shows it as a warning.
	repo, err := ticketgit.OpenRepoDirs(dirs, cwd)
	if repo == nil {
		return err
	}

	if problem := git.CheckFetchConfig(repo.Root); problem != nil {
		cmdList := strings.Join(problem.Commands, "\n  ")
		prompt := fmt.Sprintf(
			"%s\n\nWorktree statuses may not show correctly without this.\n\nFix by running:\n  %s",
			problem.Description, cmdList,
		)
		confirmed, err := confirm.Run(prompt)
		if err != nil {
			return err
		}
		if confirmed {
			if err := git.FixFetchConfig(repo.Root); err != nil {
				fmt.Fprintf(os.Stderr, "warning: failed to fix fetch config: %v\n", err)
			}
		}
	}

	// Detect which worktree the user launched from, if any.
	var activeWorktreePath string
	if info, err := git.IdentifyDir(cwd); err == nil {
		activeWorktreePath = info.WorktreeRoot
	}

	cfg, err := dirs.Load()
	if err != nil {
		return err
	}
	m := app.New(*repo, app.Settings{
		InitialRoute:       nav.ViewState{Tab: nav.TabWorktrees},
		ActiveWorktreePath: activeWorktreePath,
		Server:             serverDeps(dirs),
		Settings:           settingsFromConfig(dirs, cfg),
	})
	return runApp(dirs, m, cfg)
}

func runStatus(dirs config.Dirs, target string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	info, err := git.IdentifyDir(cwd)
	if err != nil {
		return err
	}
	if info.Repo.IsBare && info.WorktreeRoot == "" {
		return fmt.Errorf("gx status must be run from a regular repo or linked worktree")
	}

	root, err := stage.WorktreeRoot(cwd)
	if err != nil {
		return err
	}
	initialPath := ""
	if strings.TrimSpace(target) != "" {
		initialPath, err = resolveStatusTargetPath(root, cwd, target)
		if err != nil {
			return err
		}
	}

	cfg, err := dirs.Load()
	if err != nil {
		return err
	}
	repo, err := git.FindRepo(root)
	if err != nil {
		return err
	}
	m := app.New(*repo, app.Settings{
		InitialRoute:       nav.ViewState{Tab: nav.TabStatus, WorktreeRoot: root, InitialPath: initialPath},
		ActiveWorktreePath: root,
		Server:             serverDeps(dirs),
		Settings:           settingsFromConfig(dirs, cfg),
	})
	return runApp(dirs, m, cfg)
}

func runLog(dirs config.Dirs, opts LogOptions) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	info, err := git.IdentifyDir(cwd)
	if err != nil {
		return err
	}
	if info.Repo.IsBare && info.WorktreeRoot == "" {
		return fmt.Errorf("gx log must be run from a regular repo or linked worktree")
	}

	root, err := stage.WorktreeRoot(cwd)
	if err != nil {
		return err
	}
	repo, err := git.FindRepo(root)
	if err != nil {
		return err
	}

	cfg, err := dirs.Load()
	if err != nil {
		return err
	}
	m := app.New(*repo, app.Settings{
		InitialRoute:       nav.ViewState{Tab: nav.TabLog, WorktreeRoot: root, Ref: opts.Ref, FilterPath: opts.File},
		ActiveWorktreePath: root,
		Server:             serverDeps(dirs),
		Settings:           settingsFromConfig(dirs, cfg),
	})
	return runApp(dirs, m, cfg)
}

func runShow(dirs config.Dirs, ref string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	info, err := git.IdentifyDir(cwd)
	if err != nil {
		return err
	}
	if info.Repo.IsBare && info.WorktreeRoot == "" {
		return fmt.Errorf("gx show must be run from a regular repo or linked worktree")
	}

	root, err := stage.WorktreeRoot(cwd)
	if err != nil {
		return err
	}
	repo, err := git.FindRepo(root)
	if err != nil {
		return err
	}

	cfg, err := dirs.Load()
	if err != nil {
		return err
	}
	m := app.New(*repo, app.Settings{
		InitialRoute:       nav.ViewState{Tab: nav.TabLog, WorktreeRoot: root, Ref: ref},
		ActiveWorktreePath: root,
		Server:             serverDeps(dirs),
		Settings:           settingsFromConfig(dirs, cfg),
	})
	return runApp(dirs, m, cfg)
}

func runStash(dirs config.Dirs) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	info, err := git.IdentifyDir(cwd)
	if err != nil {
		return err
	}
	if info.Repo.IsBare && info.WorktreeRoot == "" {
		return fmt.Errorf("gx stash must be run from a regular repo or linked worktree")
	}

	root, err := stage.WorktreeRoot(cwd)
	if err != nil {
		return err
	}
	repo, err := git.FindRepo(root)
	if err != nil {
		return err
	}

	cfg, err := dirs.Load()
	if err != nil {
		return err
	}
	m := app.New(*repo, app.Settings{
		InitialRoute:       nav.ViewState{Tab: nav.TabStash, WorktreeRoot: root},
		ActiveWorktreePath: root,
		Server:             serverDeps(dirs),
		Settings:           settingsFromConfig(dirs, cfg),
	})
	return runApp(dirs, m, cfg)
}

func runPRs(dirs config.Dirs, allRepos bool) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	info, err := git.IdentifyDir(cwd)
	if err != nil {
		return err
	}
	if info.Repo.IsBare && info.WorktreeRoot == "" {
		return fmt.Errorf("gx prs must be run from a regular repo or linked worktree")
	}

	root, err := stage.WorktreeRoot(cwd)
	if err != nil {
		return err
	}
	repo, err := git.FindRepo(root)
	if err != nil {
		return err
	}

	cfg, err := dirs.Load()
	if err != nil {
		return err
	}
	m := app.New(*repo, app.Settings{
		InitialRoute:       nav.ViewState{Tab: nav.TabPRs, WorktreeRoot: root, AllRepos: allRepos},
		ActiveWorktreePath: root,
		Server:             serverDeps(dirs),
		Settings:           settingsFromConfig(dirs, cfg),
	})
	return runApp(dirs, m, cfg)
}

// RunTab opens the TUI on tab (`gx tickets`, `gx agents`).
func RunTab(dirs config.Dirs, tab nav.TabID) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}

	repo, root, err := tabTarget(cwd, tab)
	if err != nil {
		return err
	}

	cfg, err := dirs.Load()
	if err != nil {
		return err
	}
	m := app.New(*repo, app.Settings{
		InitialRoute:       nav.ViewState{Tab: tab, WorktreeRoot: root},
		ActiveWorktreePath: root,
		Server:             serverDeps(dirs),
		Settings:           settingsFromConfig(dirs, cfg),
	})
	return runApp(dirs, m, cfg)
}

// tabTarget finds the repo and worktree root tab opens on from cwd. The
// Agents tab spans every project, so it also opens from a bare repo's root,
// with root set to the bare repo.
func tabTarget(cwd string, tab nav.TabID) (*git.Repo, string, error) {
	info, err := git.IdentifyDir(cwd)
	if err != nil {
		return nil, "", err
	}
	if info.Repo.IsBare && info.WorktreeRoot == "" {
		if tab != nav.TabAgents {
			return nil, "", fmt.Errorf("gx %s must be run from a regular repo or linked worktree", tab)
		}
		repo, err := git.FindRepo(cwd)
		if err != nil {
			return nil, "", err
		}
		return repo, repo.Root, nil
	}

	root, err := stage.WorktreeRoot(cwd)
	if err != nil {
		return nil, "", err
	}
	repo, err := git.FindRepo(root)
	if err != nil {
		return nil, "", err
	}
	return repo, root, nil
}

// serverDeps carries the API client and the "start the server" action the TUI
// offers when it is down.
func serverDeps(dirs config.Dirs) *app.ServerDeps {
	c, err := cmdbase.ServerClient(dirs)
	if err != nil {
		return nil
	}
	tui := c.AsTUI()
	return &app.ServerDeps{Client: tui, Sessions: tui.Sessions, Admin: tui.Admin, Tickets: tui.Tickets, Queue: tui.Queue, Reads: tui.Reads, Build: getVersion(), Start: serverctl.Starter(dirs, c)}
}

// herdrUnavailable reports the herdr multiplexer missing from PATH or not
// answering; the worktrees tab uses it to hide the terminal menu.
var herdrUnavailable = func() bool {
	if _, err := serverctl.LiveProbe.LookPath("herdr"); err != nil {
		return true
	}
	return serverctl.LiveProbe.PingHerdr(agentrunner.HerdrPingTimeout) != nil
}

func settingsFromConfig(dirs config.Dirs, cfg config.Config) uisettings.Settings {
	return uisettings.Settings{
		MultiplexerDown:  herdrUnavailable(),
		UseNerdFontIcons: cfg.UseNerdFontIcons,
		ImageDiffs:       cfg.ImageDiffs,
		InputModalBottom: cfg.InputModalBottom,
		Terminal:         ui.DetectTerminal(),
		EnableNavigation: true,
		DiffContextLines: cfg.StageDiffContextLines,
		NameAliases:      cfg.NameAliases,
		TicketStore:      cfg.TicketStore.Path,
		Dirs:             dirs,
		LogConfig:        cfg.Log,
		ExecutionQueue:   cfg.ExecutionQueue,
		Notifications:    cfg.Notifications,
		Skills:           cfg.Skills,
		Agents:           cfg.Agents,
		Budget:           cfg.Budget,
		Subscription:     cfg.Subscription,
	}
}

func resolveStatusTargetPath(worktreeRoot, cwd, target string) (string, error) {
	path := filepath.Clean(target)
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	path = filepath.Clean(path)
	root := filepath.Clean(worktreeRoot)
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return "", err
	}
	if rel == "." {
		return "", fmt.Errorf("status target must be a file inside %s", worktreeRoot)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("status target %q is outside worktree root %s", target, worktreeRoot)
	}
	return filepath.ToSlash(rel), nil
}

// runApp runs the TUI with a CPU watchdog beside it: a spike is captured here
// and reported to the server, which decides whether to file a ticket.
func runApp(dirs config.Dirs, m tea.Model, cfg config.Config) error {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	if stateDir, err := dirs.StateDir(); err == nil {
		w := &cpuwatch.Watcher{
			Config: health.CPUWatchConfig(cfg.CPUWatchdog),
			Source: "tui",
			Build:  getVersion(),
			Dir:    health.CPUSpikeDir(stateDir),
			Report: func(spike cpuwatch.Spike) {
				// No server means nobody to file the ticket; the evidence stays on disk.
				cl := apiclient.New(socketpath.Path(stateDir))
				reqCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				_, _ = cl.Admin.CPUSpike(reqCtx, spike)
			},
		}
		go w.Run(ctx)
	}
	_, err := program.New(m, tea.WithFilter(app.FilterMotion)).Run()
	return err
}
