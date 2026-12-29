package sessions

import (
	"testing"
	"testing/synctest"
)

// heldWatch is a watch whose Close blocks until release is closed.
type heldWatch struct{ release chan struct{} }

func (w heldWatch) Close() { <-w.release }

func TestSubagentWatches_EndClientWaitsForAnEndInProgress(t *testing.T) {
	t.Parallel()
	key := [2]string{"session", "call"}
	stopped := make(chan struct{})
	close(stopped)
	done := heldWatch{release: stopped}
	for name, firstEnd := range map[string]func(*subagentWatches){
		"end of the client": func(s *subagentWatches) { s.endClient("gone") },
		"end of one page":   func(s *subagentWatches) { s.end("gone", key) },
		"replaced watch":    func(s *subagentWatches) { s.put("gone", key, done) },
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				var s subagentWatches
				held := heldWatch{release: make(chan struct{})}
				s.put("gone", key, held)
				go firstEnd(&s)
				synctest.Wait()

				returned := false
				go func() {
					s.endClient("gone")
					returned = true
				}()
				s.put("other", key, done)
				s.endClient("other")
				synctest.Wait()
				if returned {
					t.Error("endClient returned while a watch of the client was still closing")
				}

				close(held.release)
				synctest.Wait()
				if !returned {
					t.Error("endClient did not return after the watch closed")
				}
			})
		})
	}
}
