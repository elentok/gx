package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadMigratedCheckoutBuildLeavesTheFile(t *testing.T) {
	checkoutBuild = "1"
	t.Cleanup(func() { checkoutBuild = "" })
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := ReadMigrated(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) == `{}` {
		t.Error("returned bytes were not migrated")
	}
	onDisk, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(onDisk) != `{}` {
		t.Errorf("file = %s, want it unchanged", onDisk)
	}
}
