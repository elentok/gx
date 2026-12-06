package cmdbase

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/elentok/gx/apiclient"
)

// ReadError turns a failed read through the server into the error a command
// returns. The "is `gx server` running?" hint is only right when nothing
// listens; a server that answered 400 has its own message, which says more.
func ReadError(err error) error {
	var se *apiclient.StatusError
	switch {
	case apiclient.IsNotRunning(err):
		return fmt.Errorf("server read failed (is `gx server` running?): %w", err)
	case errors.As(err, &se) && se.Code == http.StatusBadRequest && se.Body != "":
		return errors.New(se.Body)
	default:
		return fmt.Errorf("server read failed: %w", err)
	}
}
