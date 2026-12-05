package promoter

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/server/wire/initiative"
)

// promoteMark is what this server run knows of the promote of one address.
type promoteMark struct {
	running bool
	// session is the one the ended promote started, empty when none did.
	session string
	// failure is why the ended promote left the Design in place.
	failure string
	// unfinished is set when the ended promote removed the Design and then
	// failed to create the Initiative.
	unfinished initiative.UnfinishedPromote
}

// Unfinished lists the promotes that removed their Design and created no
// Initiative, ordered by address. It knows only this server run's.
func (p *Promoter) Unfinished() []initiative.UnfinishedPromote {
	var rows []initiative.UnfinishedPromote
	p.promotes.Range(func(_, v any) bool {
		if mark, _ := v.(promoteMark); mark.unfinished != (initiative.UnfinishedPromote{}) {
			rows = append(rows, mark.unfinished)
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

// beginPromote marks the promote of addr, whose map folder is mapDir, as
// running. The returned end, the one place a promote ends, records the result
// and tells the pages that show addr. It takes the promote's answer as is: a
// refusal or an error counts as a failure while the Design is still there.
// unfinished is zero unless the create failed after the Design was removed. An
// earlier unfinished row stays listed while this one runs.
func (p *Promoter) beginPromote(addr, mapDir string) (end func(wire.SessionResult, error, initiative.UnfinishedPromote)) {
	v, _ := p.promotes.Load(addr)
	prior, _ := v.(promoteMark)
	p.promotes.Store(addr, promoteMark{running: true, unfinished: prior.unfinished})
	return func(res wire.SessionResult, err error, unfinished initiative.UnfinishedPromote) {
		var mark promoteMark
		switch {
		case unfinished != (initiative.UnfinishedPromote{}):
			mark.unfinished = unfinished
		case res.EpicCreated:
			if res.Session != nil && res.StartError == "" {
				mark.session = res.Session.ID
			}
		case !mapFileExists(mapDir):
		case err != nil:
			mark.failure = err.Error()
		default:
			mark.failure = res.Message
		}
		p.recordPromoteEnd(addr, mark)
	}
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
