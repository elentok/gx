package designs

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/elentok/gx/server/wire"
)

// promoteMark is what this server run knows of the promote of one address.
type promoteMark struct {
	running bool
	// session is the one the ended promote started, empty when none did.
	session string
	// failure is why the ended promote left the Design in place.
	failure string
}

// PromoteState says whether a promote of addr is running, and else which
// session it started or why it left the Design in place.
func (s *Designs) PromoteState(addr string) (running bool, session, failure string) {
	v, _ := s.promotes.Load(addr)
	mark, _ := v.(promoteMark)
	return mark.running, mark.session, mark.failure
}

// beginPromote marks the promote of addr, whose map folder is mapDir, as
// running. The returned end, the one place a promote ends, records the result
// and tells the pages that show addr. It takes the promote's answer as is: a
// refusal or an error counts as a failure while the Design is still there.
func (s *Designs) beginPromote(addr, mapDir string) (end func(wire.SessionResult, error)) {
	s.promotes.Store(addr, promoteMark{running: true})
	return func(res wire.SessionResult, err error) {
		var mark promoteMark
		switch {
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
		recordPromoteEnd(s, addr, mark)
	}
}

// recordPromoteEnd needs no running promote, so a failure found outside a
// request can be recorded too. An empty mark forgets addr.
func recordPromoteEnd(s *Designs, addr string, mark promoteMark) {
	if mark == (promoteMark{}) {
		s.promotes.Delete(addr)
	} else {
		s.promotes.Store(addr, mark)
	}
	s.events.Publish(wire.EventTicketChanged, addr)
}

// mapFileExists is the test for "the Design still exists".
func mapFileExists(mapDir string) bool {
	_, err := os.Stat(filepath.Join(mapDir, "ticket.md"))
	return !errors.Is(err, fs.ErrNotExist)
}
