package servertest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEditMeta_KeepsUntouchedKeys(t *testing.T) {
	t.Parallel()
	h := &Harness{SessionsDir: t.TempDir()}
	dir := filepath.Join(h.SessionsDir, "s1")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"kept":"yes","changed":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	EditMeta(t, h, "s1", func(meta map[string]any) { meta["changed"] = "new" })
	got := ReadMeta(t, h, "s1")
	if got["changed"] != "new" || got["kept"] != "yes" {
		t.Errorf("meta = %v, want changed=new and kept=yes", got)
	}
}
