package cmdbase

import (
	"errors"
	"strings"
	"testing"

	"github.com/elentok/gx/apiclient"
)

func TestReadError_OtherStatusKeepsStatusPathAndBodyWithoutHint(t *testing.T) {
	err := ReadError(&apiclient.StatusError{Status: "500 Internal Server Error", Code: 500, Path: "/v1/x", Body: "boom"})
	got := err.Error()
	if !strings.HasPrefix(got, "server read failed:") {
		t.Errorf("error = %q, want the server read failed prefix", got)
	}
	for _, want := range []string{"500 Internal Server Error", "/v1/x", "boom"} {
		if !strings.Contains(got, want) {
			t.Errorf("error = %q, lacks %q", got, want)
		}
	}
	if strings.Contains(got, "running?") {
		t.Errorf("error = %q, want no hint", got)
	}
}

func TestReadError_EmptyBadRequestBodyIsNotShownAlone(t *testing.T) {
	err := ReadError(&apiclient.StatusError{Status: "400 Bad Request", Code: 400, Path: "/v1/x"})
	if !strings.HasPrefix(err.Error(), "server read failed:") {
		t.Errorf("error = %q, want the wrapped form", err)
	}
}

func TestReadError_BadRequestIsTheBodyAlone(t *testing.T) {
	err := ReadError(&apiclient.StatusError{Code: 400, Body: "range must be 14"})
	if err.Error() != "range must be 14" || errors.Unwrap(err) != nil {
		t.Errorf("error = %v, want the body alone", err)
	}
}
