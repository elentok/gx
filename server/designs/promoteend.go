package designs

import "github.com/elentok/gx/server/wire"

// promoteMark is what this server run knows of the promote of one address.
type promoteMark struct {
	running bool
	// session is the one the ended promote started, empty when none did.
	session string
}

// PromoteState says whether a promote of addr is running, and else which
// session it started.
func (s *Designs) PromoteState(addr string) (running bool, session string) {
	v, _ := s.promotes.Load(addr)
	mark, _ := v.(promoteMark)
	return mark.running, mark.session
}

// beginPromote marks the promote of addr as running. The returned end, the one
// place a promote ends, records the result and tells the pages that show addr.
func (s *Designs) beginPromote(addr string) (end func(wire.SessionResult)) {
	s.promotes.Store(addr, promoteMark{running: true})
	return func(res wire.SessionResult) {
		if !res.EpicCreated {
			s.promotes.Delete(addr)
		} else {
			var mark promoteMark
			if res.Session != nil && res.StartError == "" {
				mark.session = res.Session.ID
			}
			s.promotes.Store(addr, mark)
		}
		s.events.Publish(wire.EventTicketChanged, addr)
	}
}
