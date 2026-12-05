package epicname_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets/epicname"
	"github.com/elentok/gx/tickets/promotecopy"
)

func TestLeftOutFolderDoesNotHideAnotherReason(t *testing.T) {
	project := t.TempDir()
	if err := os.Mkdir(filepath.Join(project, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	except := epicname.Except{Folder: "x"}
	if why, err := epicname.TakenExcept(project, "proj", "x", except); why != "" || err != nil {
		t.Errorf("TakenExcept(x) = %q, %v, want free without its own folder", why, err)
	}
	if err := os.MkdirAll(filepath.Join(project, ".archive", "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if why, err := epicname.TakenExcept(project, "proj", "x", except); !strings.Contains(why, "archive") || err != nil {
		t.Errorf("TakenExcept(x) = %q, %v, want the archived reason", why, err)
	}
}

func TestSavedCopyHoldsBothNames(t *testing.T) {
	project := t.TempDir()
	for _, name := range []string{"x", "y"} {
		if err := promotecopy.Save(project, promotecopy.Copy{Name: name}, nil); err != nil {
			t.Fatal(err)
		}
	}
	taken := func(name string, except epicname.Except) bool {
		t.Helper()
		why, err := epicname.TakenExcept(project, "proj", name, except)
		if err != nil {
			t.Fatal(err)
		}
		return why != ""
	}
	for _, name := range []string{"x", "x-design"} {
		if why, err := epicname.Taken(project, "proj", name); why == "" || err != nil {
			t.Errorf("Taken(%s) = %q, %v, want held", name, why, err)
		}
		if taken(name, epicname.Except{Copy: "x"}) {
			t.Errorf("%s is taken for its own promote", name)
		}
	}
	for _, name := range []string{"y", "y-design"} {
		if !taken(name, epicname.Except{Copy: "x"}) {
			t.Errorf("%s of another copy is free", name)
		}
	}
	for base, want := range map[string]string{"x": "x-2", "x-design": "x-design-2"} {
		if got, err := epicname.Next(project, "proj", base); got != want || err != nil {
			t.Errorf("Next(%s) = %q, %v, want %q", base, got, err, want)
		}
	}

	if err := promotecopy.Remove(project, "x"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"x", "x-design"} {
		if taken(name, epicname.Except{}) {
			t.Errorf("%s still taken after remove", name)
		}
	}
}
