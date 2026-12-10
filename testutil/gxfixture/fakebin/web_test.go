package fakebin

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildWeb(t *testing.T) {
	t.Setenv("MAKEFLAGS", "")
	t.Setenv("MAKELEVEL", "0")
	t.Run("success is quiet", func(t *testing.T) {
		dir := t.TempDir()
		marker := filepath.Join(dir, "built")
		writeMakefile(t, dir, "\t@printf 'build output\\n'\n\t@touch built\n")
		var status bytes.Buffer
		if err := BuildWeb(dir, &status, make(chan struct{})); err != nil {
			t.Fatal(err)
		}
		if got := status.String(); got != "web UI built\n" {
			t.Errorf("status = %q, want one summary line", got)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Errorf("build did not run in the supplied directory: %v", err)
		}
	})

	t.Run("failure reports only the output tail", func(t *testing.T) {
		dir := t.TempDir()
		var recipe strings.Builder
		for i := 1; i <= 14; i++ {
			fmt.Fprintf(&recipe, "\t@printf 'build line %02d\\n'\n", i)
		}
		recipe.WriteString("\t@false\n") // make prints the final line.
		writeMakefile(t, dir, recipe.String())
		var status bytes.Buffer
		err := BuildWeb(dir, &status, make(chan struct{}))
		if err == nil {
			t.Fatal("BuildWeb succeeded for a failing target")
		}
		lines := strings.Split(err.Error(), "\n")
		if len(lines) != 11 || lines[1] != "build line 06" || lines[9] != "build line 14" {
			t.Errorf("error = %q, want the failure header and the last ten build lines", err)
		}
		if status.Len() != 0 {
			t.Errorf("status = %q for a failed build", status.String())
		}
	})
}

func writeMakefile(t *testing.T, dir, recipe string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "Makefile"), []byte("web-build:\n"+recipe), 0o600); err != nil {
		t.Fatal(err)
	}
}
