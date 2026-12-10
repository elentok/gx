package scripts_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCountVerifyCatches_StoreReport(t *testing.T) {
	store := seedVerifyCatchStore(t)
	followups := filepath.Join(store, "proj", "follow-ups", "issues")
	writeFile(t, filepath.Join(followups, "03-last-day.md"), `---
id: "03"
category: bug
created_at: 2026-11-23T21:59:59Z
---
# Last day bug

Found in epic-a.
`)
	writeFile(t, filepath.Join(followups, "04-next-day.md"), `---
id: "04"
category: bug
created_at: 2026-11-23T22:00:00Z
---
# Next day bug

Found in epic-a.
`)
	jsonPath := filepath.Join(t.TempDir(), "report.json")
	report := runVerifyCatchCount(t, store, "2026-11-10", "2026-11-23", "--tz", "+02:00", "--escapes", "--json", jsonPath)
	requireVerifyFixCount(t, report)

	escapes := verifyEscapeLines(report)
	if len(escapes) != 2 || !strings.Contains(escapes[0], "proj:follow-ups/01 [bug] | Late bug") ||
		!strings.Contains(escapes[1], "proj:follow-ups/03 [bug] | Last day bug") {
		t.Errorf("escape lines = %q, want only the late bug and the last day bug", escapes)
	}

	requireVerifyCost(t, jsonPath, 4.5, 1)
}

func TestCountVerifyCatches_CostByClaimWindow(t *testing.T) {
	store := seedVerifyCatchStore(t)
	epic := filepath.Join(store, "proj", "epic-a", "issues")
	writeFile(t, filepath.Join(epic, "03-after.md"), `---
id: "03"
type: verify
claimed_at: 2026-11-23T22:00:00Z
actual_cost: 1.234375
---
# Verify after merge
`)
	writeFile(t, filepath.Join(epic, "04-unclaimed.md"), `---
id: "04"
type: verify
actual_cost: 8
---
# Unclaimed verify
`)
	for _, window := range []struct {
		name, from, to string
		cost           float64
	}{
		{name: "before", from: "2026-11-10", to: "2026-11-23", cost: 4.5},
		{name: "after", from: "2026-11-24", to: "2026-12-07", cost: 1.234375},
	} {
		t.Run(window.name, func(t *testing.T) {
			jsonPath := filepath.Join(t.TempDir(), "report.json")
			runVerifyCatchCount(t, store, window.from, window.to, "--tz", "+02:00", "--json", jsonPath)
			requireVerifyCost(t, jsonPath, window.cost, 1)
		})
	}
}

func TestCountVerifyCatches_IncompleteVerification(t *testing.T) {
	for _, tc := range []struct {
		name, partDone, collectClaim string
	}{
		{name: "unclaimed collect"},
		{name: "collect in progress", partDone: "2026-11-14T09:00:00Z", collectClaim: "2026-11-14T10:00:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := seedVerifyCatchStore(t)
			epic := filepath.Join(store, "proj", "epic-a", "issues")
			writeFile(t, filepath.Join(epic, "01-verify.md"), `---
id: "01"
type: verify
claimed_at: 2026-11-12T10:00:00Z
done_at: `+tc.partDone+`
---
# Verify part

Role: part
`)
			writeFile(t, filepath.Join(epic, "03-collect.md"), `---
id: "03"
type: verify
claimed_at: `+tc.collectClaim+`
---
# Verify collect

Role: collect
`)
			report := runVerifyCatchCount(t, store, "2026-11-10", "2026-11-23", "--escapes")
			if escapes := verifyEscapeLines(report); len(escapes) != 0 {
				t.Errorf("escape lines = %q, want none while verification is incomplete", escapes)
			}
		})
	}
}

func TestCountVerifyCatches_Unclassified(t *testing.T) {
	store := seedVerifyCatchStore(t)
	classes := filepath.Join(t.TempDir(), "empty.tsv")
	writeFile(t, classes, "")
	report := runVerifyCatchCount(t, store, "2026-11-10", "2026-11-23", "--classes", classes)
	requireVerifyFixCount(t, report)
}

func TestCountVerifyCatches_EmptyWindow(t *testing.T) {
	store := seedVerifyCatchStore(t)
	report := runVerifyCatchCount(t, store, "2026-11-24", "2026-12-07")
	rows := verifyMarkdownRows(report)
	if len(rows) != 2 || rows[0][0] != "epic" || rows[1][0] != "---" {
		t.Errorf("Markdown rows = %q, want only the header and separator", rows)
	}
}

func seedVerifyCatchStore(t *testing.T) string {
	t.Helper()
	store := t.TempDir()
	project := filepath.Join(store, "proj")
	writeFile(t, filepath.Join(project, "project.json"), `{"name":"proj"}`)
	epic := filepath.Join(project, "epic-a", "issues")
	writeFile(t, filepath.Join(epic, "01-verify.md"), `---
id: "01"
type: verify
status: done
created_at: 2026-11-10T10:00:00Z
claimed_at: 2026-11-12T10:00:00Z
done_at: 2026-11-14T10:00:00Z
actual_cost: 4.5
---
# Verify
`)
	writeFile(t, filepath.Join(epic, "02-fix.md"), `---
id: "02"
type: implement
parent: "01"
created_at: 2026-11-13T10:00:00Z
---
# Fix
`)
	followups := filepath.Join(project, "follow-ups", "issues")
	writeFile(t, filepath.Join(followups, "01-late-bug.md"), `---
id: "01"
category: bug
created_at: 2026-11-15T10:00:00Z
---
# Late bug

Found in epic-a.
`)
	writeFile(t, filepath.Join(followups, "02-early-bug.md"), `---
id: "02"
category: bug
created_at: 2026-11-13T10:00:00Z
---
# Early bug

Found in epic-a.
`)
	return store
}

func runVerifyCatchCount(t *testing.T, store, from, to string, flags ...string) string {
	t.Helper()
	args := []string{"-I", "count-verify-catches.py", "--store", store, "--from", from, "--to", to, "--md"}
	cmd := exec.CommandContext(t.Context(), "python3", append(args, flags...)...)
	cmd.Env = []string{}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("count-verify-catches.py must exit successfully: %v\n%s", err, out)
	}
	return string(out)
}

func verifyMarkdownRows(report string) [][]string {
	var rows [][]string
	for line := range strings.SplitSeq(report, "\n") {
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		rows = append(rows, cells)
	}
	return rows
}

func verifyEscapeLines(report string) []string {
	var escapes []string
	for line := range strings.SplitSeq(report, "\n") {
		if strings.HasPrefix(line, "ESC ") {
			escapes = append(escapes, line)
		}
	}
	return escapes
}

func requireVerifyFixCount(t *testing.T, report string) {
	t.Helper()
	rows := verifyMarkdownRows(report)
	if len(rows) != 3 || rows[2][0] != "proj:epic-a" {
		t.Fatalf("Markdown rows = %q, want one row for proj:epic-a", rows)
	}
	column := slices.Index(rows[0], "fix tickets")
	if column < 0 || column >= len(rows[2]) || rows[2][column] != "1" {
		t.Errorf("Markdown rows = %q, want fix tickets cell of 1", rows)
	}
}

func requireVerifyCost(t *testing.T, jsonPath string, cost float64, tickets int) {
	t.Helper()
	data, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	var details map[string]struct {
		VerifyCost    float64 `json:"verify_cost"`
		VerifyTickets int     `json:"verify_tickets"`
	}
	if err := json.Unmarshal(data, &details); err != nil {
		t.Fatal(err)
	}
	epic := details["proj:epic-a"]
	if epic.VerifyCost != cost || epic.VerifyTickets != tickets {
		t.Errorf("epic JSON details = %+v, want verify cost %v and %d verify tickets", epic, cost, tickets)
	}
}
