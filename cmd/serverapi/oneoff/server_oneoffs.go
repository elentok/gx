package oneoff

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire/oneofflist"
	"github.com/spf13/cobra"
)

// NewListCmd is `gx server one-offs`, the list the web UI's One-offs page shows.
func NewListCmd(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "one-offs",
		Short: "list every project's one-offs, newest first",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return cmdbase.ServerRead(d.Dial(), c.Context(), jsonOut, c.OutOrStdout(),
				func(ctx context.Context, cl *apiclient.Client) (oneofflist.OneOffList, error) {
					return cl.Reads.OneOffs(ctx)
				},
				printOneOffList)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	return cmd
}

func printOneOffList(w io.Writer, l oneofflist.OneOffList) error {
	for _, r := range l.OneOffs {
		// A title's own line break or tab would break the one-line-per-row shape.
		title := strings.Join(strings.Fields(r.Title), " ")
		if _, err := fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", r.Address, r.Status, r.Type, title); err != nil {
			return err
		}
	}
	return nil
}
