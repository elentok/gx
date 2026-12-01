package followuplist_test

import (
	"os"
	"testing"

	"github.com/elentok/gx/server/servertest"
)

func TestMain(m *testing.M) {
	servertest.RunSessionProcesses()
	code := m.Run()
	servertest.RemoveFakeCodex()
	os.Exit(code)
}
