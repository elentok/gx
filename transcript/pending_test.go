package transcript

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func asst(id string, input, output int) string {
	return fmt.Sprintf(`{"type":"assistant","message":{"id":%q,"usage":{"input_tokens":%d,"output_tokens":%d}}}`, id, input, output)
}

func result(toolUseID string, bytes int) string {
	return fmt.Sprintf(`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":%q,"content":%q}]}}`, toolUseID, strings.Repeat("x", bytes))
}

func writeLines(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "t.jsonl")
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPendingOccupancy(t *testing.T) {
	t.Parallel()
	const boundary = `{"type":"system","subtype":"compact_boundary"}`
	image := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":[{"type":"image","source":{"data":"` + strings.Repeat("A", 4000) + `"}},{"type":"text","text":"abcd"}]}]}}`
	copyLine := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"` + strings.Repeat("x", 400) + `"}]},"toolUseResult":{"stdout":"` + strings.Repeat("x", 400) + `"}}`
	cases := map[string]struct {
		lines []string
		id    string
		extra int
		want  int
	}{
		"result after the newest turn":     {[]string{asst("m1", 1000, 10), result("t1", 400)}, "", 0, 1000 + 10 + 100},
		"parallel results between lines":   {[]string{asst("m0", 5, 0), result("t0", 4000), asst("m1", 1000, 10), result("t1", 400), asst("m1", 1000, 20), result("t2", 800)}, "", 0, 1000 + 20 + 300},
		"earlier result not counted":       {[]string{asst("m0", 5, 0), result("t0", 4000), asst("m1", 1000, 10)}, "", 0, 1010},
		"toolUseResult copy not doubled":   {[]string{asst("m1", 1000, 0), copyLine}, "", 0, 1100},
		"image adds nothing":               {[]string{asst("m1", 1000, 0), image}, "", 0, 1001},
		"compact boundary adds nothing":    {[]string{asst("m1", 1000, 10), result("t1", 400), boundary}, "", 0, 1000},
		"payload only":                     {[]string{asst("m1", 1000, 0)}, "t1", 400, 1100},
		"payload and transcript counted 1": {[]string{asst("m1", 1000, 0), result("t1", 400)}, "t1", 400, 1100},
		"other id payload still counts":    {[]string{asst("m1", 1000, 0), result("t0", 400)}, "t1", 400, 1200},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, ok, err := PendingOccupancy(writeLines(t, c.lines...), c.id, c.extra)
			if err != nil || !ok || got != c.want {
				t.Errorf("PendingOccupancy = (%d, %v, %v), want (%d, true, nil)", got, ok, err, c.want)
			}
		})
	}
}

func TestPendingOccupancy_TurnStartsBeforeTheTailWindow(t *testing.T) {
	t.Parallel()
	lines := []string{asst("m1", 1000, 0), result("t1", 400), result("t2", 3*initialTailBytes)}
	lines = append(lines, asst("m1", 1000, 0), result("t3", 400))
	got, ok, err := PendingOccupancy(writeLines(t, lines...), "", 0)
	want := 1000 + (400+400+3*initialTailBytes)/4
	if err != nil || !ok || got != want {
		t.Errorf("PendingOccupancy = (%d, %v, %v), want (%d, true, nil)", got, ok, err, want)
	}
}

func TestLastAssistantOccupancyIn_CountsATrailingToolResult(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cwd := "/repo/worktree"
	slugDir := filepath.Join(dir, ".claude", "projects", Slugify(cwd))
	if err := os.MkdirAll(slugDir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := asst("m1", 1000, 10) + "\n" + result("t1", 400) + "\n"
	if err := os.WriteFile(filepath.Join(slugDir, "sess-1.jsonl"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	occ, ok, err := LastAssistantOccupancyIn(dir, cwd, "sess-1")
	if err != nil || !ok || occ != 1110 {
		t.Errorf("LastAssistantOccupancyIn = (%d, %v, %v), want (1110, true, nil)", occ, ok, err)
	}
}

func TestPendingOccupancy_MissingFile(t *testing.T) {
	t.Parallel()
	got, ok, err := PendingOccupancy(filepath.Join(t.TempDir(), "none.jsonl"), "", 0)
	if got != 0 || ok || err != nil {
		t.Errorf("PendingOccupancy = (%d, %v, %v), want (0, false, nil)", got, ok, err)
	}
}
