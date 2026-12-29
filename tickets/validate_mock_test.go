package tickets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestValidateProject_MockCheckPaths writes one ticket of epic "demo-impl" per
// case; "{root}" in a body or a want stands for the project dir.
func TestValidateProject_MockCheckPaths(t *testing.T) {
	t.Parallel()
	const check = "## Mock check\n\n"
	cases := []struct {
		name   string
		status string // empty: open
		body   string
		mocks  []string // files created under the project dir
		want   []string // empty: validation passes
		reject string   // text the error must not hold
	}{
		{
			name:   "missing mock at its expected path",
			body:   check + "- Mock file: `{root}/demo/mocks/01.html`\n",
			want:   []string{"## Mock check names a missing mock {root}/demo/mocks/01.html (there is no file at this path)"},
			reject: "(expected",
		},
		{
			name:   "stat fails for another reason",
			body:   check + "- Mock file: `{root}/demo/mocks/01.html/mocks/02.html`\n",
			mocks:  []string{"demo/mocks/01.html"},
			want:   []string{"## Mock check names a mock {root}/demo/mocks/01.html/mocks/02.html that cannot be checked (not a directory)"},
			reject: "missing mock",
		},
		{
			name: "missing Mock file path",
			body: check + "- Mock file: `{root}/mocks/01.html`\n",
			want: []string{"missing mock {root}/mocks/01.html", "expected {root}/demo/mocks/01.html"},
		},
		{
			name:  "existing Mock file path",
			body:  check + "- Mock file: `{root}/demo/mocks/01.html`\n",
			mocks: []string{"demo/mocks/01.html"},
		},
		{
			name:  "draft shape resolves",
			body:  check + "Fixture scenario: demo\n\n- $(gx tickets root)/demo/mocks/01.html, calm, 1100px, parts: top-bar\n",
			mocks: []string{"demo/mocks/01.html"},
		},
		{
			name:  "backticked draft shape and a state anchor",
			body:  check + "- `$(gx tickets root)/demo/mocks/01.html`, calm.\n- See $(gx tickets root)/demo/mocks/01.html#busy.\n",
			mocks: []string{"demo/mocks/01.html"},
		},
		{
			name: "missing draft shape",
			body: check + "- $(gx tickets root)/mocks/01.html, calm, 1100px\n",
			want: []string{"missing mock {root}/mocks/01.html", "expected {root}/demo/mocks/01.html"},
		},
		{
			name:  "file under another map",
			body:  check + "- Mock file: `{root}/mocks/01.html`\n",
			mocks: []string{"other/mocks/01.html"},
			want:  []string{"expected {root}/other/mocks/01.html"},
		},
		{
			name: "Mock file value outside a mocks dir",
			body: check + "- Mock file: {root}/demo/01.html\n",
			want: []string{"missing mock {root}/demo/01.html", "expected {root}/demo/mocks/01.html"},
		},
		{
			name: "unfilled placeholder",
			body: check + "- Mock file: `<full path>`\n",
			want: []string{"missing mock <full path>", "expected {root}/demo/mocks/<file name>"},
		},
		{
			name: "home dir path",
			body: check + "- Mock file: `~/gx-no-such-dir/mocks/01.html`\n",
			want: []string{"/gx-no-such-dir/mocks/01.html", "expected {root}/demo/mocks/01.html"},
		},
		{
			name: "prose and links are not references",
			body: check + "The files in mocks/ are stored. See [it](https://host/#/files/mocks/01.html).\n",
		},
		{
			name:  "part the mock lacks",
			body:  check + "- Mock file: `{root}/demo/mocks/01.html`\n- Parts this ticket builds: banner\n",
			mocks: []string{"demo/mocks/01.html"},
		},
		{
			name:  "per-state line with a part from another state",
			body:  check + "- {root}/demo/mocks/01.html, calm, 390px, parts: strip-spend\n",
			mocks: []string{"demo/mocks/01.html"},
		},
		{
			name:  "state the mock lacks",
			body:  check + "- {root}/demo/mocks/01.html, busy, 390px, parts: top-bar\n",
			mocks: []string{"demo/mocks/01.html"},
			want:  []string{"names a state busy", "(parts: strip-spend, top-bar; states: calm)"},
		},
		{name: "done ticket", status: "done", body: check + "- Mock file: `{root}/mocks/01.html`\n"},
		{name: "cancelled ticket", status: "cancelled", body: check + "- Mock file: `{root}/mocks/01.html`\n"},
		{
			name: "missing mock under Mock states",
			body: "## Mock states\n\n- $(gx tickets root)/mocks/01.html\n",
			want: []string{"## Mock states names a missing mock {root}/mocks/01.html", "expected {root}/demo/mocks/01.html"},
		},
		{
			name:  "existing mock under Mock states",
			body:  "## Mock states\n\n- $(gx tickets root)/demo/mocks/01.html\n",
			mocks: []string{"demo/mocks/01.html"},
		},
		{
			name: "doubled project folder in a text fence under Mock states",
			body: "## Mock states\n\n```text\nMock file: $(gx tickets root)/proj/demo/mocks/01.html\n```\n",
			want: []string{"## Mock states names a missing mock {root}/proj/demo/mocks/01.html"},
		},
		{name: "third section", body: "## Notes\n\n- $(gx tickets root)/mocks/01.html\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			expand := func(s string) string { return strings.ReplaceAll(s, "{root}", root) }
			status := tc.status
			if status == "" {
				status = "open"
			}
			ticket := filepath.Join(root, "demo-impl", "issues", "01-a.md")
			files := map[string]string{
				filepath.Join(root, "demo-impl", "ticket.md"): "---\nkind: loop\nstatus: open\n---\n\n# demo-impl\n",
				ticket: "---\nid: \"01\"\nstatus: " + status + "\ntype: implement\n---\n\n# A\n\n" + expand(tc.body),
			}
			for _, m := range tc.mocks {
				files[filepath.Join(root, m)] = `<html data-mock-part="strip-spend"><div data-mock-state="calm"><b data-mock-part="top-bar"></b></div></html>`
				mapDir, _, _ := strings.Cut(m, "/")
				files[filepath.Join(root, mapDir, "ticket.md")] = "---\nkind: map\nstatus: open\n---\n\n# Map\n"
			}
			files[filepath.Join(root, "demo", "ticket.md")] = "---\nkind: map\nstatus: open\nslices:\n  - {epic: demo-impl, branch: demo-impl}\n---\n\n# Map\n"
			for path, content := range files {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}

			err := ValidateProject(root)
			if len(tc.want) == 0 {
				if err != nil {
					t.Fatalf("ValidateProject: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("ValidateProject passed, want a missing mock error")
			}
			for _, want := range append(tc.want, ticket) {
				if !strings.Contains(err.Error(), expand(want)) {
					t.Errorf("err = %q, want it to contain %q", err, expand(want))
				}
			}
			if tc.reject != "" && strings.Contains(err.Error(), tc.reject) {
				t.Errorf("err = %q, want no %q", err, tc.reject)
			}
			if n := len(strings.Split(err.Error(), "\n")); n != 1 {
				t.Errorf("want one error, got %d: %v", n, err)
			}
		})
	}
}
