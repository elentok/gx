package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strconv"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/server/wire/mockreview"

	"github.com/spf13/cobra"
)

func newTicketsMockReviewCmd(d Deps) *cobra.Command {
	var jsonOut, open bool
	cmd := &cobra.Command{
		Use:   "review <project:epic>",
		Short: "read an epic's mock review",
		Long: "A review becomes readable once gx pauses the mock review ticket for the\n" +
			"Person, after that ticket reports finished. Before that, the groups and mock\n" +
			"updates already recorded are listed as not shown yet.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			return cmdbase.ServerRead(d.Dial(), c.Context(), jsonOut, c.OutOrStdout(),
				func(ctx context.Context, cl *apiclient.Client) (mockreview.Review, error) {
					return cl.Tickets.MockReview(ctx, args[0])
				},
				func(w io.Writer, r mockreview.Review) error {
					if open {
						return printOpenDifferences(w, r)
					}
					return printMockReview(w, r)
				})
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	cmd.Flags().BoolVar(&open, "open", false, "print the open differences per screen, with the ids mock groups takes")
	return cmd
}

func printOpenDifferences(w io.Writer, r mockreview.Review) error {
	if len(r.Open) == 0 {
		_, err := fmt.Fprintln(w, "no open differences")
		return err
	}
	for _, s := range r.Open {
		if _, err := fmt.Fprintf(w, "%s  %s  %spx\n", s.File, s.State, s.Width); err != nil {
			return err
		}
		for _, d := range s.Differences {
			if _, err := fmt.Fprintf(w, "  %s  %s  %s  mock %q  built %q\n", d.ID, d.Part, d.Property, d.MockValue, d.BuiltValue); err != nil {
				return err
			}
		}
	}
	return nil
}

func printMockReview(w io.Writer, r mockreview.Review) error {
	if r.State != mockreview.StateNone {
		if err := printShownReview(w, r); err != nil {
			return err
		}
	}
	if r.Pending != nil {
		return printPendingRound(w, *r.Pending)
	}
	if r.State == mockreview.StateNone {
		_, err := fmt.Fprintln(w, "no mock review")
		return err
	}
	return nil
}

func printPendingRound(w io.Writer, p mockreview.PendingRound) error {
	if _, err := fmt.Fprintln(w, "round recorded, not shown yet: the review shows it once gx pauses the mock review ticket for the Person, after that ticket reports finished"); err != nil {
		return err
	}
	for _, g := range p.Groups {
		if err := printGroupLine(w, g.ID, g.Title, g.Screens); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(w, "%d mock updates\n", p.Updates)
	return err
}

func printGroupLine(w io.Writer, id, title string, screens int) error {
	_, err := fmt.Fprintf(w, "%s  %s (%d screens)\n", id, title, screens)
	return err
}

func printShownReview(w io.Writer, r mockreview.Review) error {
	if _, err := fmt.Fprintf(w, "%s: %d of %d groups answered, %d mock updates\n", r.State, r.Answered, r.Total, r.Updates); err != nil {
		return err
	}
	for _, g := range r.Groups {
		if err := printGroupLine(w, g.ID, g.Title, len(g.Screens)); err != nil {
			return err
		}
	}
	for _, repair := range r.Repairs {
		if _, err := fmt.Fprintf(w, "%s  %s\n", repair.ID, repair.Title); err != nil {
			return err
		}
	}
	return nil
}

func newTicketsMockPictureCmd(d Deps) *cobra.Command {
	var group, repair, side, out string
	var screen int
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "picture <project:epic> (--group <id> --screen <n> | --repair <id>) --side <side>",
		Short: "read one picture of an epic's mock review",
		Long: "--side is mock or built for a group's screen (--screen counts from 0), and\n" +
			"before or after for a repair. --out names the file to write; without it the\n" +
			"picture goes to stdout.",
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if (group == "") == (repair == "") {
				return errors.New("give one of --group and --repair")
			}
			query := url.Values{"address": {args[0]}, "side": {side}}
			if repair != "" {
				query.Set("repair", repair)
			} else {
				query.Set("group", group)
				query.Set("screen", strconv.Itoa(screen))
			}
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			data, err := cl.Tickets.MockReviewPicture(c.Context(), "/v1/mock-review/picture?"+query.Encode())
			if err != nil {
				return err
			}
			if out != "" {
				if err := os.WriteFile(out, data, 0o644); err != nil {
					return err
				}
			}
			switch {
			case jsonOut:
				// With --out the bytes are in the file, so they are not repeated.
				result := struct {
					Out  string `json:"out,omitempty"`
					Data []byte `json:"data,omitempty"`
				}{Out: out}
				if out == "" {
					result.Data = data
				}
				return json.NewEncoder(c.OutOrStdout()).Encode(result)
			case out == "":
				_, err = c.OutOrStdout().Write(data)
				return err
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit JSON: the file written, or the picture as base64")
	cmd.Flags().StringVar(&group, "group", "", "the group's id")
	cmd.Flags().IntVar(&screen, "screen", 0, "the screen's index in the group")
	cmd.Flags().StringVar(&repair, "repair", "", "the repair's id")
	cmd.Flags().StringVar(&side, "side", "", "mock, built, before or after")
	cmd.Flags().StringVar(&out, "out", "", "the file to write")
	return cmd
}
