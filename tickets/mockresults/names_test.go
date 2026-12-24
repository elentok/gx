package mockresults

import "testing"

func TestPictureUnit_Names(t *testing.T) {
	u := PictureUnit{TicketPath: "/e/issues/01.md", File: "/e/mocks/a.html", State: "down", Width: "390"}
	mock, build := u.Names()
	if mock != "mocks%2Fa.html,down,390,mock.png" || build != "mocks%2Fa.html,down,390,build.png" {
		t.Errorf("Names = %q, %q", mock, build)
	}
}
