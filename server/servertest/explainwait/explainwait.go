// Package explainwait waits for a harness's explain answer. It lives apart from
// servertest to stay under its size guard.
package explainwait

import (
	"context"
	"testing"
	"time"

	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/server/wire"
)

// For polls the explain answer of address for 10s until ok holds for
// its verdict; an error counts as not yet matched. what names the wanted answer.
func For(t *testing.T, h *servertest.Harness, address, what string, ok func(verdict string) bool) {
	t.Helper()
	var ex wire.Explanation
	var err error
	if !servertest.Poll(10*time.Second, func() bool {
		ex, err = h.Client.Reads.Explain(context.Background(), address)
		return err == nil && ok(ex.Verdict)
	}) {
		t.Fatalf("explain %s = %+v, %v; want %s", address, ex, err, what)
	}
}
