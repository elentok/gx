// Package loginwait tests the Claude login reports of ralphloop's iteration
// wait. It is apart because ralphloop is at its test size limit.
package loginwait

import (
	"fmt"
	"os"
	"testing"

	"github.com/elentok/gx/ralphloop/internal/fakes"
	"go.uber.org/goleak"
)

func TestMain(m *testing.M) {
	state, err := os.MkdirTemp("", "gx-ralphloop-state")
	if err != nil {
		panic(err)
	}
	fakes.StateDir = state
	code := m.Run()
	os.RemoveAll(state)
	if code == 0 {
		if err := goleak.Find(); err != nil {
			fmt.Fprintf(os.Stderr, "goleak: %v\n", err)
			code = 1
		}
	}
	os.Exit(code)
}
