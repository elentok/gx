package limits

import (
	"net/http"

	"github.com/elentok/gx/server/wire"
)

// reportWrite ignores the report and reads the stored windows back: only gx's own
// readings change them. The route stays, and never refuses, so that installed
// statuslines keep exiting 0.
func (l *Limits) reportWrite(w http.ResponseWriter, _ *http.Request) {
	stored := l.store.read()
	wire.WriteJSON(w, wire.LimitsReportResult{FiveHour: stored.FiveHour, SevenDay: stored.SevenDay})
}
