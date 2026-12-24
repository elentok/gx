package ui

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/brief/pathenv"
)

//go:embed page.mjs
var pageScript string

func newPage(d Deps) *cobra.Command {
	var dir string
	cmd := &cobra.Command{
		Use:   "page <route>",
		Short: "list the parts of the project that one page renders",
		Long: `List the page component of a React Router route and every part of the project
it renders, each with its file. The frame section lists the layout components of
the parent routes, and their parts. Only files that the module script of
index.html imports are read. <route> is the pattern as the project declares it,
such as /epics or /e/*. It needs Node and the project's own TypeScript 7.1 or
newer, and writes nothing.`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error { return d.page(dir, args[0]) },
	}
	cmd.Flags().StringVar(&dir, "dir", "", "the React project's directory")
	return cmd
}

func (d Deps) page(dir, route string) error {
	cwd, err := d.Cwd()
	if err != nil {
		return err
	}
	if cwd, err = filepath.EvalSymlinks(cwd); err != nil {
		return err
	}
	if dir == "" {
		dir, err = findProject(cwd)
	} else if dir, err = d.AbsPath(dir); err == nil {
		named := dir
		if dir, err = filepath.EvalSymlinks(dir); errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("--dir %s does not exist.%s", named, readTheCode)
		}
	}
	if err != nil {
		return err
	}
	node, err := pathenv.LookPath(d.Env.Env, "node")
	if err != nil {
		return fmt.Errorf("node not found on PATH: %w.%s", err, readTheCode)
	}
	script := exec.Command(node, "--input-type=module", "-", dir, cwd, route)
	script.Dir, script.Env = dir, d.Env.Env
	script.Stdin = strings.NewReader(pageScript)
	var stderr bytes.Buffer
	script.Stderr = &stderr
	out, err := script.Output()
	if err != nil {
		if message := strings.TrimSpace(stderr.String()); message != "" {
			return errors.New(message)
		}
		return fmt.Errorf("node failed: %w.%s", err, readTheCode)
	}
	_, err = d.Stdout.Write(out)
	return err
}
