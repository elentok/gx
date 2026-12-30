// Package presentations is `gx presentations`: the verbs that read and write
// presentations straight in the docs folder. The server is only pinged after a
// write.
package presentations

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/presentations"
	"github.com/elentok/gx/tickets"
)

// Deps is the runtime context of every command in this package.
type Deps struct {
	cmdbase.Env
}

// New builds `gx presentations`.
func New(d Deps) *cobra.Command {
	cmd := &cobra.Command{Use: "presentations", Short: "create, save, show and list presentations and add images"}
	cmd.AddCommand(newCreate(d), newSave(d), newShow(d), newList(d), newAddImage(d))
	return cmd
}

func newAddImage(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "add-image <project:name> <image>",
		Short: "copy an image into a presentation and print its file name",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			address, path, err := d.resolve(args[0])
			if err != nil {
				return err
			}
			source, err := d.AbsPath(args[1])
			if err != nil {
				return err
			}
			name, err := presentations.AddImage(path, source)
			if errors.Is(err, presentations.ErrNoPresentation) {
				return fmt.Errorf("no presentation %s", address)
			} else if err != nil {
				return err
			}
			d.ping(address)
			_, err = fmt.Fprintln(c.OutOrStdout(), name)
			return err
		},
	}
}

func newSave(d Deps) *cobra.Command {
	var base string
	cmd := &cobra.Command{
		Use:   "save <project:name> <file> --base <revision>",
		Short: "replace a presentation with a JSON file",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			address, path, err := d.resolve(args[0])
			if err != nil {
				return err
			}
			data, err := d.readInput(args[1])
			if err != nil {
				return err
			}
			warnings, err := presentations.Save(path, data, base)
			readAgain := fmt.Sprintf("read it again with `gx presentations show %s`", address)
			switch {
			case errors.Is(err, presentations.ErrStale):
				return fmt.Errorf("presentation %s changed since revision %s; %s", address, base, readAgain)
			case errors.Is(err, presentations.ErrNoPresentation):
				return fmt.Errorf("no presentation %s; %s", address, readAgain)
			case err != nil:
				return err
			}
			d.ping(address)
			return d.report(c, address, warnings)
		},
	}
	cmd.Flags().StringVar(&base, "base", "", "revision that `show` printed for the version you changed")
	_ = cmd.MarkFlagRequired("base")
	return cmd
}

func newList(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "print each presentation's address and title",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			cfg, err := d.Dirs().Load()
			if err != nil {
				return err
			}
			dataDir, err := d.Dirs().DataDir()
			if err != nil {
				return err
			}
			entries, err := presentations.List(cfg.TicketStore.Path, dataDir)
			if err != nil {
				return err
			}
			for _, e := range entries {
				// A title may hold a line break, and each presentation gets one line.
				title := strings.Join(strings.Fields(e.Title), " ")
				if e.Unreadable {
					title = "(unreadable)"
				}
				if _, err := fmt.Fprintf(c.OutOrStdout(), "%s\t%s\n", e.Address(), title); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// report prints what a write did: each warning on stderr, then the page link.
func (d Deps) report(c *cobra.Command, address string, warnings []string) error {
	for _, w := range warnings {
		if _, err := fmt.Fprintln(c.ErrOrStderr(), "warning: "+w); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintln(c.OutOrStdout(), d.pageLink(address))
	return err
}

func (d Deps) readInput(arg string) ([]byte, error) {
	path, err := d.AbsPath(arg)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

func newCreate(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "create <project:name> <file>",
		Short: "save a new presentation from a JSON file",
		Args:  cobra.ExactArgs(2),
		RunE: func(c *cobra.Command, args []string) error {
			address, path, err := d.resolve(args[0])
			if err != nil {
				return err
			}
			data, err := d.readInput(args[1])
			if err != nil {
				return err
			}
			warnings, err := presentations.Create(path, data)
			if errors.Is(err, fs.ErrExist) {
				return fmt.Errorf("presentation %s already exists", address)
			} else if err != nil {
				return err
			}
			d.ping(address)
			return d.report(c, address, warnings)
		},
	}
}

func newShow(d Deps) *cobra.Command {
	return &cobra.Command{
		Use:   "show <project:name>",
		Short: "print a presentation's JSON, and its revision on stderr",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			address, path, err := d.resolve(args[0])
			if err != nil {
				return err
			}
			data, err := presentations.Read(path)
			if errors.Is(err, presentations.ErrNoPresentation) {
				return fmt.Errorf("no presentation %s", address)
			} else if err != nil {
				return err
			}
			if _, err := c.OutOrStdout().Write(data); err != nil {
				return err
			}
			_, err = fmt.Fprintf(c.ErrOrStderr(), "revision: %s\n", presentations.Revision(data))
			return err
		},
	}
}

// resolve turns "project:name", or a bare name for the current folder's project,
// into the full address and the path of its file.
func (d Deps) resolve(arg string) (address, path string, err error) {
	cwd, err := d.Cwd()
	if err != nil {
		return "", "", err
	}
	projectDir, project, name, err := tickets.ResolveEpicTarget(d.Dirs(), cwd, arg)
	if err != nil {
		return "", "", err
	}
	if err := presentations.CheckName(name); err != nil {
		return "", "", err
	}
	dataDir, err := d.Dirs().DataDir()
	if err != nil {
		return "", "", err
	}
	return project + ":" + name, presentations.File(dataDir, filepath.Base(projectDir), name), nil
}
