package bindir

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckBinDir(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, mode os.FileMode) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("a", 0o755)
	write("b", 0o755)
	plain := write("plain", 0o644)
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		dir   string
		names []string
		want  string
	}{
		{"relative dir", "rel/dir", []string{"a"}, `GX_TEST_FIXTURE_BIN_DIR must be an absolute path: "rel/dir"`},
		{"missing file", dir, []string{"a", "nope"}, fmt.Sprintf("GX_TEST_FIXTURE_BIN_DIR: stat %s: no such file or directory", filepath.Join(dir, "nope"))},
		{"directory", dir, []string{"sub"}, fmt.Sprintf("GX_TEST_FIXTURE_BIN_DIR: %q is not an executable file", filepath.Join(dir, "sub"))},
		{"not executable", dir, []string{"plain"}, fmt.Sprintf("GX_TEST_FIXTURE_BIN_DIR: %q is not an executable file", plain)},
		{"all good", dir, []string{"a", "b"}, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ""
			if err := CheckBinDir(tt.dir, tt.names...); err != nil {
				got = err.Error()
			}
			if got != tt.want {
				t.Fatalf("CheckBinDir error = %q, want %q", got, tt.want)
			}
		})
	}
}
