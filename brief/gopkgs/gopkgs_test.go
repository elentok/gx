package gopkgs

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestMissingOnBase_AFlagValueIsNoPackage(t *testing.T) {
	t.Parallel()
	caller, base := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(caller, "new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(caller, "new", "a.go"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, flag := range []string{
		"-list", "-blockprofilerate", "-memprofilerate", "-mutexprofilefraction", "-pgo",
		"-buildmode", "-compiler", "-gccgoflags", "-installsuffix",
	} {
		args := []string{flag, "X", "./new"}

		missing, all := MissingOnBase(caller, base, args)

		if !slices.Equal(missing, []string{"./new"}) || !all {
			t.Errorf("%s: missing = %q (all: %v), want ./new and all", flag, missing, all)
		}
		if got, want := Drop(args, missing), []string{flag, "X"}; !slices.Equal(got, want) {
			t.Errorf("%s: Drop = %q, want %q", flag, got, want)
		}
	}
}
