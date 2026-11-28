// Package devbuild holds `gx server build`, which starts a Dev build on the
// server, and `gx server build status`.
package devbuild

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/ops"
)

// NewCmd returns the `build` command with its `status` child.
func NewCmd(env cmdbase.Env) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "build",
		Short: "Start a Dev build: `make install` in the Dev checkout",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			cl, err := env.Dial()()
			if err != nil {
				return err
			}
			return runStart(c.Context(), cl, c.OutOrStdout(), jsonOut)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the structured result (or refusal) as JSON")
	cmd.AddCommand(newStatusCmd(env))
	return cmd
}

func newStatusCmd(env cmdbase.Env) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Show the running Dev build or the last result",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			cl, err := env.Dial()()
			if err != nil {
				return err
			}
			return runStatus(c.Context(), cl, c.OutOrStdout(), jsonOut)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit the build status as JSON")
	return cmd
}

func runStart(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool) error {
	res, err := cl.Admin.StartDevBuild(ctx)
	switch {
	case apiclient.IsNotRunning(err):
		res = ops.DevBuildStartResult{Refused: true, Reason: wire.ReasonServerNotRunning, Message: "no server is running; start it with `gx server start`"}
	case err != nil:
		return fmt.Errorf("server write failed: %w", err)
	}
	if jsonOut {
		return cmdbase.EncodeProvenanceRefusal(w, res, res.Refused)
	}
	if res.Refused {
		return fmt.Errorf("refused (%s): %s", res.Reason, res.Message)
	}
	_, err = fmt.Fprintln(w, "Dev build started; see `gx server build status`")
	return err
}

func runStatus(ctx context.Context, cl *apiclient.Client, w io.Writer, jsonOut bool) error {
	st, err := cl.Admin.DevBuild(ctx)
	if err != nil {
		return fmt.Errorf("server read failed: %w", err)
	}
	if jsonOut {
		return cmdbase.EncodeProvenance(w, st, cmdbase.ViaServer, cmdbase.CallerActor(os.Getwd))
	}
	lines := []string{statusLine(st)}
	if st.LogPath != "" {
		lines = append(lines, "log: "+st.LogPath)
	}
	_, err = fmt.Fprintln(w, strings.Join(append(lines, st.Output...), "\n"))
	return err
}

func statusLine(st ops.DevBuildStatus) string {
	checkout := st.Checkout
	if checkout == "" {
		checkout = "no Dev checkout"
	}
	line := fmt.Sprintf("%s: %s", st.State, checkout)
	if st.DurationMs != nil {
		took := (time.Duration(*st.DurationMs) * time.Millisecond).Round(time.Second)
		if st.State == ops.DevBuildStateRunning {
			line += fmt.Sprintf(", %s elapsed", took)
		} else {
			line += fmt.Sprintf(", took %s", took)
		}
	}
	if st.State == ops.DevBuildStateFailed {
		if st.ExitCode != nil {
			line += fmt.Sprintf(", exit code %d", *st.ExitCode)
		} else {
			line += ", " + st.Reason
		}
	}
	return line
}
