package repair

import (
	"errors"
	"testing"

	"github.com/elentok/gx/tickets/schema"
)

func TestCheckLandable_Classifies(t *testing.T) {
	cases := []struct {
		name    string
		ticket  schema.Ticket
		want    landing
		refusal string
	}{
		{name: "done", ticket: schema.Ticket{Status: schema.StatusDone}, want: landCommits},
		{name: "finished commitless", ticket: schema.Ticket{Status: schema.StatusClaimed, IterationStatus: schema.IterationStatusFinished, Commitless: true}, want: landCloseCommitless},
		{name: "unfinished commitless", ticket: schema.Ticket{Status: schema.StatusClaimed, Commitless: true}, refusal: ReasonCommitless},
		{name: "open", ticket: schema.Ticket{Status: schema.StatusOpen}, refusal: ReasonStatusRefused},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := checkLandable("01", c.ticket)
			if c.refusal != "" {
				var refusal *RefusalError
				if !errors.As(err, &refusal) || refusal.Reason != c.refusal {
					t.Fatalf("err = %v, want refusal %s", err, c.refusal)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("got (%v, %v), want %v", got, err, c.want)
			}
		})
	}
}
