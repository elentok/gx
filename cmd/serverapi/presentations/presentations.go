// Package presentations is `gx server presentations`.
package presentations

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire/presentationlist"
)

// NewCmd builds `gx server presentations`.
func NewCmd(d cmdbase.Env) *cobra.Command {
	cmd := &cobra.Command{Use: "presentations", Short: "call the server about presentations"}
	var jsonOut bool
	changed := &cobra.Command{
		Use:   "changed",
		Short: "tell the server the docs folder changed so it commits at once",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			ctx := c.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			if err := cl.Presentations.Changed(ctx, presentationlist.ChangedRequest{}); err != nil {
				return fmt.Errorf("server ping failed: %w", err)
			}
			if jsonOut {
				ack := map[string]bool{"committed": true}
				return cmdbase.WriteStamped(c.OutOrStdout(), ack, cmdbase.ViaServer, cmdbase.CallerActor(os.Getwd))
			}
			return nil
		},
	}
	changed.Flags().BoolVar(&jsonOut, "json", false, "emit the acknowledgement as JSON")
	cmd.AddCommand(changed, newShowCmd(d), newListCmd(d))
	return cmd
}

func newListCmd(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	var q presentationlist.ListQuery
	cmd := &cobra.Command{
		Use:   "list",
		Short: "list every project's presentations, newest change first",
		Args:  cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return cmdbase.ServerRead(d.Dial(), c.Context(), jsonOut, c.OutOrStdout(),
				func(ctx context.Context, cl *apiclient.Client) (presentationlist.PresentationList, error) {
					return cl.Presentations.List(ctx, q)
				},
				printList)
		},
	}
	cmd.Flags().StringVar(&q.Search, "search", "", "only those matching the title, project or words on a slide")
	cmd.Flags().IntVar(&q.Limit, "limit", 0, "most rows to list (default 50)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	return cmd
}

func newShowCmd(d cmdbase.Env) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "show <project>:<name>",
		Short: "show one presentation",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return cmdbase.ServerRead(d.Dial(), c.Context(), jsonOut, c.OutOrStdout(),
				func(ctx context.Context, cl *apiclient.Client) (presentationlist.Presentation, error) {
					p, err := cl.Presentations.Show(ctx, args[0])
					// ReadError passes a server's body through for a 400 only.
					var se *apiclient.StatusError
					if errors.As(err, &se) && se.Code == http.StatusNotFound {
						return p, errors.New(se.Body)
					}
					return p, err
				},
				printPresentation)
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	return cmd
}

// line keeps a title's own line breaks and tabs out of a one-line-per-row text.
func line(s string) string { return strings.Join(strings.Fields(s), " ") }

func printList(w io.Writer, l presentationlist.PresentationList) error {
	var b strings.Builder
	for _, p := range l.Presentations {
		count := strconv.Itoa(p.SlideCount)
		if p.Unreadable {
			count = "unreadable"
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\n", p.Address, count, line(p.Title))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func printPresentation(w io.Writer, p presentationlist.Presentation) error {
	var b strings.Builder
	fmt.Fprintf(&b, "%s\t%s\n", p.Address, line(p.Title))
	if p.Reason != "" {
		fmt.Fprintln(&b, p.Reason)
	}
	for i, s := range p.Slides {
		fmt.Fprintf(&b, "%d\t%s\t%s\n", i+1, s.Layout, line(s.Title))
		for _, column := range s.Columns {
			for _, part := range column {
				switch {
				case part.Type == "":
					fmt.Fprintf(&b, "\t%s\n", part.Problem)
				case part.Problem != "":
					fmt.Fprintf(&b, "\t%s (%s)\n", part.Type, part.Problem)
				default:
					fmt.Fprintf(&b, "\t%s\n", part.Type)
				}
			}
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}
