package ticketsflow

import (
	"io"

	"github.com/elentok/gx/tickets/typedticket"
)

// runTicketsEnsureCodeReview checks whether epicPath already has a `type:
// code-review` ticket among its published issues, and adds an open stub when it
// has none. gx-to-tickets and the gx-cleanup skill call this instead of each
// carrying their own copy of the check-and-create logic.
func runTicketsEnsureCodeReview(epicPath string, w io.Writer) error {
	return typedticket.Ensure(epicPath, w, typedticket.CodeReview(epicPath))
}
