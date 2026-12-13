package migrations

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/config"
)

func TestCheckoutProjects(t *testing.T) {
	store, checkout := t.TempDir(), t.TempDir()
	project := filepath.Join(store, "proj")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"name":"gx","repo":%q}`, checkout)
	if err := os.WriteFile(filepath.Join(project, config.ProjectFileName), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	live := filepath.Join(checkout, "live")
	if err := os.MkdirAll(live, 0o755); err != nil {
		t.Fatal(err)
	}

	of := CheckoutProjects([]string{project})
	for folder, want := range map[string]string{
		checkout:                                 "gx",
		live:                                     "gx",
		filepath.Join(checkout, "gone-worktree"): "gx", // deleted, still under the checkout
		filepath.Join(checkout+"-sibling", "x"):  "",
		filepath.Join(t.TempDir(), "gone", "dir"): "", // deleted, under no checkout
		"/work": "",
	} {
		if got := of(folder); got != want {
			t.Errorf("CheckoutProjects(%q) = %q, want %q", folder, got, want)
		}
	}
}
