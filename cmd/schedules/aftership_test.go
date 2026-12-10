package schedules

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestAfterShipWatch(t *testing.T) {
	const name = "After-ship verify watch"
	const address = "gx:after-ship-verify-watch"
	prompt, err := os.ReadFile("../../scripts/after-ship-watch.prompt.md")
	if err != nil {
		t.Fatal(err)
	}

	s := startSessionFor(t, "gx")
	out, err := s.run(string(prompt), "schedules", "create", "--name", name,
		"--project", "gx", "--day", "mon", "--time", "09:00", "--tier", "worker", "--prompt", "-")
	if err != nil || strings.TrimSpace(out) != address {
		t.Fatalf("create = %q, err = %v, want %q", out, err, address)
	}

	rowPrefix := name + "\tmon\t09:00\t"
	out, err = s.run("", "schedules", "list")
	if err != nil || strings.Count(out, "\n") != 1 || !strings.HasPrefix(out, rowPrefix) {
		t.Errorf("list = %q, err = %v, want one row beginning with %q", out, err, rowPrefix)
	}

	out, err = s.run("", "schedules", "show", address)
	if err != nil || !strings.HasPrefix(out, rowPrefix) || !strings.Contains(out, "\nproject: gx\n") {
		t.Fatalf("show = %q, err = %v, want %q and project gx", out, err, rowPrefix)
	}
	_, shown, ok := strings.Cut(out, "\nprompt:\n")
	if !ok {
		t.Fatalf("show has no prompt: %q", out)
	}
	for _, anchor := range []string{
		"usage-cost-watch-verify-cost-impl", "14 days", "gx notify", "25%", "gx-follow-up",
		"20%", "actual_cost", "--escapes",
	} {
		if !strings.Contains(shown, anchor) {
			t.Errorf("show prompt is missing %q", anchor)
		}
	}
	if !slices.ContainsFunc(strings.Split(shown, "\n"), func(line string) bool {
		return strings.TrimSpace(line) == "gx schedules delete "+address
	}) {
		t.Errorf("show prompt has no delete command for %s", address)
	}

	out, err = s.run("", "schedules", "delete", address)
	if err != nil || strings.TrimSpace(out) != address {
		t.Fatalf("delete = %q, err = %v, want %q", out, err, address)
	}
	out, err = s.run("", "schedules", "show", address)
	if err == nil || !strings.Contains(err.Error(), "unknown-schedule") {
		t.Errorf("show after delete = %q, err = %v, want unknown-schedule", out, err)
	}
}
