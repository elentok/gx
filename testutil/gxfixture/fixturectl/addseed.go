package fixturectl

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/elentok/gx/apiclient"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/testutil/gxfixture/output"
	"github.com/elentok/gx/testutil/gxfixture/spec"
	"github.com/elentok/gx/testutil/gxfixture/spec/judgeseed"
)

// AddResults is the `add-results` subcommand: it writes n more closed results
// of the judge scenario into a running fixture, so the Follow-ups page has
// more than one page of them.
func AddResults(target string, n int) error {
	return withFixture("add results to", target, func(info output.Output) error {
		return addResults(info, n, time.Now(), ping)
	})
}

// AddReadyEpic is the `add-ready-epic` subcommand: it writes the judge
// scenario's Ready epic into another project of a running fixture.
func AddReadyEpic(target, project string) error {
	return withFixture("add a Ready epic to", target, func(info output.Output) error {
		return addReadyEpic(info, project, time.Now(), ping)
	})
}

func withFixture(verb, target string, do func(output.Output) error) error {
	worktree, roots, err := lookupScope()
	if err != nil {
		return err
	}
	info, err := findFixture(verb, target, worktree, roots, openTimeout, func() { <-time.After(openPoll) })
	if err != nil {
		return err
	}
	return do(info)
}

func ping(socket, address string) error {
	ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
	defer cancel()
	return apiclient.New(socket).Tickets.Changed(ctx, address)
}

func addResults(info output.Output, n int, now time.Time, changed func(socket, address string) error) error {
	if n < 1 {
		return fmt.Errorf("n is %d, want at least 1", n)
	}
	return writeEpic(info, judgeseed.MoreResults(n, now), "", "", changed)
}

func addReadyEpic(info output.Output, project string, now time.Time, changed func(socket, address string) error) error {
	epic, meta, body := judgeseed.ReadyEpicIn(project, false, now)
	return writeEpic(info, epic, meta, body, changed)
}

// writeEpic writes the epic's tickets (and its ticket.md when meta is set) into the
// fixture's store, then tells the server about each ticket.
func writeEpic(info output.Output, e spec.Epic, meta, body string, changed func(socket, address string) error) error {
	data, err := dataHome(info)
	if err != nil {
		return err
	}
	store := filepath.Join(data, "gx", "tickets")
	if err := servertest.WriteEpic(store, e.Project, e.Name); err != nil {
		return err
	}
	if meta != "" {
		md := filepath.Join(store, e.Project, e.Name, "ticket.md")
		if err := os.WriteFile(md, []byte("---\n"+meta+"---\n"+body), 0o644); err != nil {
			return err
		}
	}
	for _, tk := range e.Tickets {
		if err := servertest.WriteTicketFile(store, e.Project, e.Name, tk.ID, tk.Slug, tk.Opts); err != nil {
			return err
		}
		if err := changed(info.Socket, e.Project+":"+e.Name+"/"+tk.ID); err != nil {
			return err
		}
	}
	return nil
}
