package sessions

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/server/sessions/mapepics"
	"github.com/elentok/gx/server/wire"
	"github.com/elentok/gx/tickets"
)

// Only sessions that have not exited hold map claims, and never the session
// that is picking. A live Design session on the map may hold any claim.
func TestClaimHolders(t *testing.T) {
	t.Parallel()
	live, exited := wire.SessionStatus{State: wire.SessionIdle}, wire.SessionStatus{State: wire.SessionExited}
	for name, tc := range map[string]struct {
		metas []Meta
		want  mapepics.ClaimHolders
	}{
		"exited design": {[]Meta{{ID: "a", Flow: tickets.FlowDesign, Ticket: "p:map", DesignTicket: "03", Status: exited}}, mapepics.ClaimHolders{IDs: map[string]bool{}}},
		"self":          {[]Meta{{ID: "me", Flow: tickets.FlowDesign, Ticket: "p:map", DesignTicket: "03", Status: live}}, mapepics.ClaimHolders{IDs: map[string]bool{}}},
		"live design":   {[]Meta{{ID: "a", Flow: tickets.FlowDesign, Ticket: "p:map", Status: live}}, mapepics.ClaimHolders{All: true, IDs: map[string]bool{}}},
		"other map":     {[]Meta{{ID: "a", Flow: tickets.FlowDesign, Ticket: "p:other", Status: live}}, mapepics.ClaimHolders{IDs: map[string]bool{}}},
		"live ticket session": {[]Meta{
			{ID: "a", Ticket: "p:map/04", Status: live},
			{ID: "b", FixOf: "p:map/05", Status: live},
			{ID: "c", Ticket: "p:map/06", Status: exited},
		}, mapepics.ClaimHolders{IDs: map[string]bool{"04": true, "05": true}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			sessions := t.TempDir()
			for _, m := range tc.metas {
				dir := filepath.Join(sessions, m.ID)
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := WriteMeta(dir, m); err != nil {
					t.Fatal(err)
				}
			}
			mg := &Manager{cfg: SessionsConfig{SessionsDir: sessions}, log: slog.New(slog.DiscardHandler)}
			got := mg.claimHolders("p:map", "me")
			if got.All != tc.want.All || len(got.IDs) != len(tc.want.IDs) {
				t.Fatalf("holders = %+v, want %+v", got, tc.want)
			}
			for id := range tc.want.IDs {
				if !got.IDs[id] {
					t.Errorf("holders = %+v, want %s held", got, id)
				}
			}
		})
	}
}
