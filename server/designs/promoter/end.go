package promoter

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/initiative"
	"github.com/elentok/gx/server/wire/ops"
	"github.com/elentok/gx/tickets/promotecopy"
)

// promoteMark is what this server run knows of the promote of one address.
type promoteMark struct {
	running bool
	// session is the one the ended promote started, empty when none did.
	session string
	// failure is why the ended promote left the Design in place.
	failure string
	// unfinished is set when the ended promote removed the Design and then
	// failed to create the Initiative, or could not read its saved copy.
	unfinished *initiative.UnfinishedPromote
}

type outcomeKind int

const (
	// outcomeCreated made the Initiative.
	outcomeCreated outcomeKind = iota + 1
	// outcomeKept left the Design in place, or found none to work on.
	outcomeKept
	// outcomeUnfinished left the saved copy, for Try again.
	outcomeUnfinished
	// outcomeHalted is the promote-halt test hook acting as a crash.
	outcomeHalted
)

// outcome is how one promote ended: the answer to its caller and what is
// remembered of it.
type outcome struct {
	kind outcomeKind
	res  wire.SessionResult
	err  error
	mark promoteMark
}

func created(res wire.SessionResult) outcome {
	var mark promoteMark
	if res.Session != nil && res.StartError == "" {
		mark.session = res.Session.ID
	}
	return outcome{kind: outcomeCreated, res: res, mark: mark}
}

// kept is the outcome of a refusal or an error. Its reason is remembered only
// while the map folder mapDir still holds a Design to show it on.
func kept(mapDir string, res wire.SessionResult, err error) outcome {
	var mark promoteMark
	if mapFileExists(mapDir) {
		mark.failure = res.Message
		if err != nil {
			mark.failure = err.Error()
		}
	}
	return outcome{kind: outcomeKept, res: res, err: err, mark: mark}
}

func unfinished(projectDir, addr, name string, cause error) outcome {
	copyDir := promotecopy.Dir(projectDir, name)
	return outcome{
		kind: outcomeUnfinished,
		res: wire.SessionResult{
			Reason:  ops.ReasonPromoteDesignDeleted,
			Message: fmt.Sprintf("the Design was deleted, but the Initiative was not created: %v. The saved copy of the inputs is at %s", cause, copyDir),
		},
		mark: promoteMark{unfinished: &initiative.UnfinishedPromote{Address: addr, Error: cause.Error(), CopyPath: copyDir}},
	}
}

// Unfinished lists the promotes that left their saved copy, ordered by address.
// It knows only this server run's.
func (p *Promoter) Unfinished() []initiative.UnfinishedPromote {
	var rows []initiative.UnfinishedPromote
	p.promotes.Range(func(_, v any) bool {
		if mark, _ := v.(promoteMark); mark.unfinished != nil {
			rows = append(rows, *mark.unfinished)
		}
		return true
	})
	slices.SortFunc(rows, func(a, b initiative.UnfinishedPromote) int { return strings.Compare(a.Address, b.Address) })
	return rows
}

// State says whether a promote of addr is running, and else which session it
// started or why it left the Design in place.
func (p *Promoter) State(addr string) (running bool, session, failure string) {
	v, _ := p.promotes.Load(addr)
	mark, _ := v.(promoteMark)
	return mark.running, mark.session, mark.failure
}

// Forget drops what is known of the promote of addr, whose Design was deleted,
// and publishes the change.
func (p *Promoter) Forget(addr string) { p.recordPromoteEnd(addr, promoteMark{}) }

// beginPromote marks the promote of addr as running. The returned end, the one
// place a promote ends, records the outcome and tells the pages that show addr.
// An earlier unfinished row stays listed while this one runs.
func (p *Promoter) beginPromote(addr string) (end func(outcome)) {
	v, _ := p.promotes.Load(addr)
	prior, _ := v.(promoteMark)
	p.promotes.Store(addr, promoteMark{running: true, unfinished: prior.unfinished})
	return func(o outcome) { p.recordPromoteEnd(addr, o.mark) }
}

// recordPromoteEnd needs no running promote, so a failure found outside a
// request can be recorded too. An empty mark forgets addr.
func (p *Promoter) recordPromoteEnd(addr string, mark promoteMark) {
	if mark == (promoteMark{}) {
		p.promotes.Delete(addr)
	} else {
		p.promotes.Store(addr, mark)
	}
	p.events.Publish(wire.EventTicketChanged, addr)
}

// mapFileExists is the test for "the Design still exists".
func mapFileExists(mapDir string) bool {
	_, err := os.Stat(filepath.Join(mapDir, "ticket.md"))
	return !errors.Is(err, fs.ErrNotExist)
}
