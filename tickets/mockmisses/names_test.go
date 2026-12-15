package mockmisses

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const namesMockHTML = `<html><div data-mock-state="hold-phone"><b data-mock-part="strip-spend"></b><i data-mock-part='close-spend'></i></div></html>`

func TestMisses_Names(t *testing.T) {
	t.Parallel()
	const real = "(parts: close-spend, strip-spend; states: hold-phone)"
	cases := []struct {
		name  string
		files map[string]string // under <root>/demo/mocks
		check string            // lines after "## Mock check"
		want  []string          // each must be contained in one miss; empty: none
	}{
		{
			name:  "all names exist",
			files: map[string]string{"01.html": namesMockHTML},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- States: `hold-phone` at `390px`\n- Parts this ticket builds: strip-spend, `close-spend`\n",
		},
		{
			name: "names in the saved iframe form",
			files: map[string]string{"01.html": `<section data-mock-state="gear-menu" data-mock-width="1280" data-mock-height="800">
  <iframe title="gear-menu" srcdoc='<!doctype html><html><b data-mock-part="x"></b></html>'></iframe>
</section>`},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- States: `gear-menu` at `1280px`\n- Parts this ticket builds: x\n",
		},
		{
			name:  "wrong part",
			files: map[string]string{"01.html": namesMockHTML},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- Parts this ticket builds: banner\n",
			want:  []string{"names a part banner that mock {root}/demo/mocks/01.html does not have " + real},
		},
		{
			name:  "wrong state",
			files: map[string]string{"01.html": namesMockHTML},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- States: `hold` at `390px`\n",
			want:  []string{"names a state hold that mock"},
		},
		{
			name:  "name only in the second mock file",
			files: map[string]string{"01.html": "<html></html>", "02.html": namesMockHTML},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- Mock file: `{root}/demo/mocks/02.html`\n- Parts this ticket builds: strip-spend\n",
		},
		{
			name:  "missing mock file adds no name miss",
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- Parts this ticket builds: banner\n",
			want:  []string{"names a missing mock"},
		},
		{
			name:  "none and placeholder are skipped",
			files: map[string]string{"01.html": namesMockHTML},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- States: `<state>` at `390px`\n- Parts this ticket builds: none\n",
		},
		{
			name:  "same wrong name twice is one miss",
			files: map[string]string{"01.html": namesMockHTML},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- Parts this ticket builds: banner, banner\n",
			want:  []string{"names a part banner"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			for name, content := range tc.files {
				path := filepath.Join(root, "demo", "mocks", name)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			body := "## Mock check\n\n" + strings.ReplaceAll(tc.check, "{root}", root)
			misses := Misses(root, "demo", body)
			if len(misses) != len(tc.want) {
				t.Fatalf("misses = %q, want %d", misses, len(tc.want))
			}
			for i, want := range tc.want {
				if want = strings.ReplaceAll(want, "{root}", root); !strings.Contains(misses[i], want) {
					t.Errorf("miss %d = %q, want it to contain %q", i, misses[i], want)
				}
			}
		})
	}
}
