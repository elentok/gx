package tickets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateTickets_ReportsOnlyTheNamedTickets(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	issues := filepath.Join(root, "demo", "issues")
	if err := os.MkdirAll(issues, 0o755); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(issues, "01-a.md")
	mine := filepath.Join(issues, "02-b.md")
	clean := filepath.Join(issues, "03-c.md")
	files := map[string]string{
		filepath.Join(root, "demo", "ticket.md"): "---\nkind: loop\nstatus: open\n---\n\n# demo\n",
		// The other ticket's error text contains mine's path.
		other: "---\nid: \"01\"\nstatus: open\ntype: implement\n---\n\n# A\n\n## Mock check\n\n- Mock file: `" + mine + ".html`\n",
		mine:  "---\nid: \"02\"\nstatus: open\ntype: implement\nblocked_by: [\"99\"]\n---\n\n# B\n",
		clean: "---\nid: \"03\"\nstatus: open\ntype: implement\n---\n\n# C\n",
	}
	for path, content := range files {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	err := ValidateTickets(root, []string{mine})
	if err == nil {
		t.Fatal("ValidateTickets passed, want the unknown blocker")
	}
	if got := err.Error(); !strings.HasPrefix(got, mine+": ") || strings.Contains(got, "\n") {
		t.Errorf("err = %q, want one error of %s", got, mine)
	}
	if err := ValidateTickets(root, []string{clean}); err != nil {
		t.Errorf("ValidateTickets(clean): %v", err)
	}
}
