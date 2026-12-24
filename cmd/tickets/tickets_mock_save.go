package tickets

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/wire/mockreview"

	"github.com/spf13/cobra"
)

// choiceClear is the --choice that clears an answer, which the wire sends empty.
const choiceClear = "clear"

func newTicketsMockAnswerCmd(d Deps) *cobra.Command {
	var group, choice, note string
	var screen mockreview.ScreenRef
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "answer <project:epic> --group <id> --choice <fix|keep|clear>",
		Short: "save or clear an answer in a waiting mock review",
		Long:  "The answer is for the whole group, or for one screen with --file, --state and --width.",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if choice == "" {
				return errors.New("give --choice")
			}
			req := mockreview.AnswerRequest{Address: args[0], Group: group, Choice: mockreview.Choice(choice), Note: note}
			if choice == choiceClear {
				req.Choice = ""
			}
			if screen != (mockreview.ScreenRef{}) {
				req.Screen = &screen
			}
			return saveMockReview(d, c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (mockreview.Saved, error) {
				return cl.Tickets.SaveMockAnswer(ctx, req)
			})
		},
	}
	cmd.Flags().StringVar(&group, "group", "", "the group's id")
	cmd.Flags().StringVar(&choice, "choice", "", "fix, keep or clear")
	cmd.Flags().StringVar(&note, "note", "", "a note on the answer")
	cmd.Flags().StringVar(&screen.File, "file", "", "the screen's mock file")
	cmd.Flags().StringVar(&screen.State, "state", "", "the screen's state")
	cmd.Flags().StringVar(&screen.Width, "width", "", "the screen's width")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	return cmd
}

func newTicketsMockMarkCmd(d Deps) *cobra.Command {
	var repair, choice string
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "mark <project:epic> --repair <id> --choice <undo|keep>",
		Short: "save undo or keep on a repair in a waiting mock review",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			req := mockreview.MarkRequest{Address: args[0], Repair: repair, Choice: mockreview.MarkChoice(choice)}
			return saveMockReview(d, c, jsonOut, func(ctx context.Context, cl *apiclient.Client) (mockreview.Saved, error) {
				return cl.Tickets.SaveMockMark(ctx, req)
			})
		},
	}
	cmd.Flags().StringVar(&repair, "repair", "", "the repair's id")
	cmd.Flags().StringVar(&choice, "choice", "", "undo or keep")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	return cmd
}

func newTicketsMockFinishCmd(d Deps) *cobra.Command {
	var jsonOut bool
	cmd := &cobra.Command{
		Use:   "finish <project:epic>",
		Short: "finish a waiting mock review and create its fix tickets",
		Args:  cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			cl, err := d.Dial()()
			if err != nil {
				return err
			}
			res, err := cl.Tickets.FinishMockReview(c.Context(), mockreview.FinishRequest{Address: args[0]})
			if err != nil {
				return err
			}
			if jsonOut {
				return json.NewEncoder(c.OutOrStdout()).Encode(res)
			}
			_, err = fmt.Fprintf(c.OutOrStdout(), "finished: %d fix tickets %s\n", len(res.FixTickets), strings.Join(res.FixTickets, " "))
			return err
		},
	}
	cmd.Flags().BoolVar(&jsonOut, "json", false, "emit structured JSON instead of human-readable text")
	return cmd
}

// saveMockReview runs one mock review save and prints the group count.
func saveMockReview(d Deps, c *cobra.Command, jsonOut bool, save func(context.Context, *apiclient.Client) (mockreview.Saved, error)) error {
	cl, err := d.Dial()()
	if err != nil {
		return err
	}
	saved, err := save(c.Context(), cl)
	if err != nil {
		return err
	}
	if jsonOut {
		return json.NewEncoder(c.OutOrStdout()).Encode(saved)
	}
	_, err = fmt.Fprintf(c.OutOrStdout(), "saved: %d of %d groups answered\n", saved.Answered, saved.Total)
	return err
}
