package limits

import (
	"net/http"

	"github.com/elentok/gx/server/wire"
)

// refreshWrite takes one reading of both providers and answers when it ends. A
// caller that goes away stops waiting; the reading goes on.
func (l *Limits) refreshWrite(w http.ResponseWriter, r *http.Request) {
	got, err := l.Refresh(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	wire.WriteJSON(w, wire.UsageRefreshResult{Claude: refreshProvider(got.Claude), Codex: refreshProvider(got.Codex)})
}

func refreshProvider(p ProviderReading) wire.UsageRefreshProvider {
	return wire.UsageRefreshProvider{State: wire.UsageRefreshState(p.Outcome), LimitsReport: p.Windows}
}
