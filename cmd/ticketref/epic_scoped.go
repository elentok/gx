package ticketref

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/config"
	"github.com/elentok/gx/tickets"

	"github.com/spf13/cobra"
)

// projectEpicRe matches `project:epic`, the cross-project spelling of an epic.
var projectEpicRe = regexp.MustCompile(`^([^:/\s]+):([^:/\s]+)$`)

// SplitProjectEpic splits the cross-project spelling `project:epic`; ok is
// false for anything else.
func SplitProjectEpic(s string) (project, epic string, ok bool) {
	m := projectEpicRe.FindStringSubmatch(s)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

// ResolveAddTarget turns add's argument into the epic to allocate in and the
// parent ticket id: an epic (a path, or a bare name that inside a registered
// project always means the project's tracker, created if missing), `project:epic` for an
// epic of another registered project, or a ticket address, which names the
// epic and the parent in one go.
func ResolveAddTarget(env cmdbase.Env, arg, parentFlag string) (epicPath, parent string, err error) {
	cwd, err := env.Getwd()
	if err != nil {
		return "", "", err
	}
	dirs := env.Dirs()
	epicPath = ResolveEpicArg(dirs, arg, cwd)
	bare := !strings.ContainsRune(arg, filepath.Separator)
	// Inside a registered project a bare name that is not a tracker epic means
	// the tracker, even when the current folder holds a folder of that name.
	_, rootErr := tickets.RootForDirs(dirs, cwd)
	if isDir(epicPath) && !(bare && epicPath == arg && rootErr == nil) {
		return epicTarget(arg, epicPath, parentFlag)
	}
	if project, epic, ok := SplitProjectEpic(arg); ok {
		root, err := ProjectRoot(dirs, cwd, project)
		if err != nil {
			return "", "", err
		}
		return epicTarget(arg, filepath.Join(root, epic), parentFlag)
	}
	_, t, findErr := FindWriteTicket(dirs, cwd, arg)
	if findErr != nil {
		var ae *tickets.AddressError
		if errors.As(findErr, &ae) && (ae.Code == tickets.CodeOldAddress || ae.Code == tickets.CodeAmbiguousOriginal) {
			return "", "", findErr
		}
		// A bare slug that names no existing epic would be created relative to
		// cwd. Only a registered project's tracker may hold it, so refuse when
		// cwd belongs to none.
		if bare {
			root, rootErr := tickets.RootForDirs(dirs, cwd)
			if rootErr != nil {
				return "", "", rootErr
			}
			// The epic folder may be gone, every one-off in it aged out.
			return epicTarget(arg, filepath.Join(root, arg), parentFlag)
		}
		return epicTarget(arg, epicPath, parentFlag)
	}
	if tickets.IsAgedOutPath(t.Path) {
		return "", "", tickets.AgedOutRefusal(arg)
	}
	if parentFlag != "" && parentFlag != t.Identifier {
		return "", "", fmt.Errorf("--parent %s conflicts with ticket address %s, which already makes the new ticket a child of %s; use `add %s` or `add <epic> --parent %s`", parentFlag, arg, t.Identifier, arg, parentFlag)
	}
	return filepath.Dir(filepath.Dir(t.Path)), t.Identifier, nil
}

// epicTarget is ResolveAddTarget's answer for an arg naming an epic. It refuses
// an aged-out folder, an epic that exists only under .archive, and a parent that
// is an aged-out one-off.
func epicTarget(arg, epicPath, parent string) (string, string, error) {
	if isAgedOut(epicPath) {
		return "", "", tickets.AgedOutRefusal(arg)
	}
	archived := filepath.Join(tickets.ArchiveDir(filepath.Dir(epicPath)), filepath.Base(epicPath))
	if !isDir(epicPath) && isDir(archived) {
		return "", "", tickets.ArchivedEpicRefusal(arg)
	}
	if err := RefuseAgedOutParent(epicPath, parent); err != nil {
		return "", "", err
	}
	return epicPath, parent, nil
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// RefuseAgedOutParent refuses parent when it is an aged-out one-off of the epic
// at epicPath. An empty parent passes.
func RefuseAgedOutParent(epicPath, parent string) error {
	if parent == "" {
		return nil
	}
	projectDir := filepath.Dir(epicPath)
	addr := tickets.Address{Project: tickets.ProjectName(projectDir), Epic: filepath.Base(epicPath), ID: parent}
	if refusal := tickets.RefuseAgedOut(projectDir, addr); refusal != nil {
		return refusal
	}
	return nil
}

// CompleteEpicNames lists the current epic directory names under cwd's repo,
// read live off disk, for epic-scoped commands' shell completion.
func CompleteEpicNames(dirs config.Dirs, cwd string) ([]string, error) {
	root, err := tickets.RootForDirs(dirs, cwd)
	if err != nil {
		return nil, err
	}
	epics, err := tickets.Load(root)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(epics))
	for _, epic := range epics {
		names = append(names, epic.Name)
	}
	return names, nil
}

// NewEpicScopedCmd builds a cobra command that takes a single epic argument:
// cwd resolution, ResolveEpicArg, and shell-completion via CompleteEpicNames
// are wired once here so epic-scoped subcommands (ensure-code-review, add,
// filter-run-log, ...) don't each hand-roll the same boilerplate. run
// receives the resolved epic path, the raw args (for any extra positional
// args beyond the epic), and the command's output writer.
func NewEpicScopedCmd(env cmdbase.Env, use, short string, run func(epicPath string, args []string, out io.Writer) error) *cobra.Command {
	return &cobra.Command{
		Use:   use,
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cwd, err := env.Getwd()
			if err != nil {
				return err
			}
			return run(ResolveEpicArg(env.Dirs(), args[0], cwd), args, c.OutOrStdout())
		},
		ValidArgsFunction: func(_ *cobra.Command, _ []string, _ string) ([]string, cobra.ShellCompDirective) {
			cwd, err := env.Getwd()
			if err != nil {
				return nil, cobra.ShellCompDirectiveError
			}
			names, err := CompleteEpicNames(env.Dirs(), cwd)
			if err != nil {
				return nil, cobra.ShellCompDirectiveError
			}
			return names, cobra.ShellCompDirectiveNoFileComp
		},
	}
}
