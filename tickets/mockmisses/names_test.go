package mockmisses

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/config"
)

const namesMockHTML = `<html><div data-mock-state="hold-phone"><b data-mock-part="strip-spend"></b><i data-mock-part='close-spend'></i></div></html>`

const (
	twoStateHTML = `<div data-mock-state="calm"><b data-mock-part="calm-part"></b></div><div data-mock-state="busy"><b data-mock-part="busy-part"></b></div>`
	mock37d03    = `<div data-mock-state="queued-read-only"><b data-mock-part="queued-message"></b><b data-mock-part="image-badge"></b></div>`
	mock37d07    = `<div data-mock-state="held-queue-not-ready"><b data-mock-part="queued-strip"></b></div>`
	iframeMock   = `<section data-mock-state="gear-menu"><iframe srcdoc='<html><b data-mock-part="x"></b></html>'></iframe></section>`
)

func TestStateParts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	inline := write("inline.html", `<b data-mock-part="loose"></b>`+twoStateHTML)
	iframe := write("iframe.html", iframeMock)

	if got, err := StateParts(inline, "busy"); err != nil || strings.Join(got, ",") != "busy-part" {
		t.Errorf("inline busy = %q, %v", got, err)
	}
	if got, err := StateParts(iframe, "gear-menu"); err != nil || strings.Join(got, ",") != "x" {
		t.Errorf("iframe gear-menu = %q, %v", got, err)
	}
	if got, _ := StateParts(inline, "calm"); slices.Contains(got, "loose") {
		t.Errorf("a part outside every state element was returned: %q", got)
	}
	if _, err := StateParts(inline, "nope"); err == nil || !strings.Contains(err.Error(), "calm, busy") {
		t.Errorf("missing state error = %v, want one naming the states", err)
	}
	if _, err := StateParts(filepath.Join(dir, "gone.html"), "calm"); err == nil {
		t.Error("missing file: want an error")
	}
}

// A saved click selector may look like a part attribute; it names no part.
func TestStateParts_StoredClickSelector(t *testing.T) {
	t.Parallel()
	file := filepath.Join(t.TempDir(), "saved.html")
	section := `<section data-mock-state="a" data-mock-clicks="[&#34;[data-mock-part=\&#34;x\&#34;]&#34;]">` +
		`<iframe srcdoc='<b data-mock-part="y"></b>'></iframe></section>`
	if err := os.WriteFile(file, []byte(section), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := loadMock(file)
	if err != nil || !slices.Equal(doc.states, []string{"a"}) || !slices.Equal(doc.all, []string{"y"}) {
		t.Errorf("states = %q, parts = %q, %v", doc.states, doc.all, err)
	}
}

func TestStateParts_StoredMocks(t *testing.T) {
	t.Parallel()
	root := config.DefaultTicketStoreConfig().Path
	if root == "" {
		t.Skip("no ticket root")
	}
	checked := 0
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".html" || !strings.Contains(path, "/mocks/") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		copyPath := filepath.Join(t.TempDir(), "copy.html")
		if err := os.WriteFile(copyPath, data, 0o644); err != nil {
			t.Fatal(err)
		}
		doc, err := loadMock(copyPath)
		if err != nil || len(doc.states) == 0 {
			if strings.Contains(string(data), "data-mock-state") {
				t.Errorf("%s: no state found (err %v)", path, err)
			}
			return nil
		}
		checked++
		return nil
	})
	if checked == 0 {
		t.Skip("no stored mock with a state")
	}
}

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
			want:  []string{"names a part banner that mock {root}/demo/mocks/01.html does not have in any listed state " + real},
		},
		{
			name:  "wrong part in a listed state",
			files: map[string]string{"01.html": namesMockHTML},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- States: `hold-phone` at `390px`\n- Parts this ticket builds: banner\n",
			want:  []string{"names a part banner that mock {root}/demo/mocks/01.html does not have in state hold-phone " + real},
		},
		{
			name:  "part in a state the ticket does not list",
			files: map[string]string{"01.html": twoStateHTML},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- States: `calm` at `390px`\n- Parts this ticket builds: busy-part\n",
			want:  []string{"names a part busy-part that mock {root}/demo/mocks/01.html does not have in state calm"},
		},
		{
			name:  "part outside every state element",
			files: map[string]string{"01.html": `<b data-mock-part="loose"></b>` + twoStateHTML},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- States: `calm` at `390px`\n- Parts this ticket builds: loose\n",
			want:  []string{"names a part loose"},
		},
		{
			name:  "per-state line is clean",
			files: map[string]string{"01.html": twoStateHTML},
			check: "- {root}/demo/mocks/01.html, busy, 390px, parts: busy-part\n",
		},
		{
			name:  "per-state line with a part from another state",
			files: map[string]string{"01.html": twoStateHTML},
			check: "- {root}/demo/mocks/01.html, busy, 390px, parts: calm-part\n",
			want:  []string{"names a part calm-part that mock {root}/demo/mocks/01.html does not have in state busy"},
		},
		{
			name:  "per-state line with a missing state",
			files: map[string]string{"01.html": twoStateHTML},
			check: "- {root}/demo/mocks/01.html, nope, 390px, parts: calm-part\n",
			want:  []string{"names a state nope that mock {root}/demo/mocks/01.html does not have"},
		},
		{
			name:  "37d defective body",
			files: map[string]string{"03-image-review.html": mock37d03, "07-state-changes.html": mock37d07},
			check: "- Mock file: `{root}/demo/mocks/03-image-review.html`\n- States: queued-read-only at 370px; also {root}/demo/mocks/07-state-changes.html held-queue-not-ready at 370px\n- Parts this ticket builds: queued-strip, image-badge\n- Fixture scenario: composer-states\n",
			want:  []string{"names a part queued-strip that mock {root}/demo/mocks/03-image-review.html does not have in state queued-read-only"},
		},
		{
			name:  "37d fixed old form",
			files: map[string]string{"03-image-review.html": mock37d03, "07-state-changes.html": mock37d07},
			check: "- Mock file: `{root}/demo/mocks/03-image-review.html`\n- States: queued-read-only at 370px; also {root}/demo/mocks/07-state-changes.html held-queue-not-ready at 370px\n- Parts this ticket builds: queued-message, image-badge\n",
		},
		{
			name:  "37d fixed per-state form",
			files: map[string]string{"03-image-review.html": mock37d03, "07-state-changes.html": mock37d07},
			check: "- {root}/demo/mocks/03-image-review.html, queued-read-only, 370px, parts: queued-message, image-badge\n",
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
			want:  []string{"names a part strip-spend that mock {root}/demo/mocks/01.html, {root}/demo/mocks/02.html does not have in any listed state"},
		},
		{
			name:  "name in a listed state of the second mock file",
			files: map[string]string{"01.html": "<html></html>", "02.html": namesMockHTML},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- Mock file: `{root}/demo/mocks/02.html`\n- States: `hold-phone` at `390px`\n- Parts this ticket builds: strip-spend\n",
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
		{
			name:  "old prefixes in styling facts beside per-state lines",
			files: map[string]string{"01.html": twoStateHTML},
			check: "- {root}/demo/mocks/01.html, busy, 390px, parts: busy-part\n\n### Styling facts\n\n- States: `nope` at `390px`\n- Parts this ticket builds: banner\n",
		},
		{
			name:  "old prefixes under a deeper heading without per-state lines",
			files: map[string]string{"01.html": twoStateHTML},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n\n#### Notes\n\n- States: `nope` at `390px`\n- Parts this ticket builds: banner\n",
		},
		{
			name:  "old prefixes above any heading beside per-state lines",
			files: map[string]string{"01.html": twoStateHTML},
			check: "- States: `nope` at `390px`\n- Parts this ticket builds: banner\n- {root}/demo/mocks/01.html, busy, 390px, parts: busy-part\n",
		},
		{
			name:  "dotted part the mock has",
			files: map[string]string{"01.html": `<div data-mock-state="s"><b data-mock-part="title-row-a.b"></b></div>`},
			check: "- {root}/demo/mocks/01.html, s, 390px, parts: title-row-a.b.\n",
		},
		{
			name:  "dotted part the mock does not have",
			files: map[string]string{"01.html": twoStateHTML},
			check: "- {root}/demo/mocks/01.html, busy, 390px, parts: busy-part, title-row-a.b.\n",
			want:  []string{"names a part title-row-a.b that mock {root}/demo/mocks/01.html does not have in state busy"},
		},
		{
			name:  "state found in a later file without a path",
			files: map[string]string{"01.html": namesMockHTML, "02.html": twoStateHTML},
			check: "- Mock file: `{root}/demo/mocks/01.html`\n- Mock file: `{root}/demo/mocks/02.html`\n- States: `queued-nowhere` at `390px`; `hold-phone` at `390px`\n- States: `busy` at `390px`, `calm` at `390px`\n",
			want:  []string{"names a state queued-nowhere that mock {root}/demo/mocks/01.html, {root}/demo/mocks/02.html does not have"},
		},
		{
			name:  "per-state width with a note",
			files: map[string]string{"01.html": twoStateHTML},
			check: "- {root}/demo/mocks/01.html, busy, `390px` (phone), parts: calm-part\n",
			want:  []string{"names a part calm-part that mock {root}/demo/mocks/01.html does not have in state busy"},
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
			misses := Misses(root, "demo", body, nil)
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

func TestUnits(t *testing.T) {
	cases := []struct {
		name  string
		check string
		want  []Unit
	}{
		{
			name:  "per-state form",
			check: "- /p/demo/mocks/01.html, down, 390px, parts: `a`, `b`\n- /p/demo/mocks/01.html, up, 1280, parts: a",
			want: []Unit{
				{"/p/demo/mocks/01.html", "down", "390", []string{"a", "b"}},
				{"/p/demo/mocks/01.html", "up", "1280", []string{"a"}},
			},
		},
		{
			name:  "dotted parts in both line forms",
			check: "- /p/demo/mocks/01.html, down, 390px, parts: page, title-row-docs-store.push-remote.",
			want:  []Unit{{"/p/demo/mocks/01.html", "down", "390", []string{"page", "title-row-docs-store.push-remote"}}},
		},
		{
			name:  "dotted parts in the old form",
			check: "- Mock file: `/p/demo/mocks/01.html`\n- States: `hold-phone` at `390px`\n- Parts this ticket builds: page, title-row-docs-store.push-remote.",
			want:  []Unit{{"/p/demo/mocks/01.html", "hold-phone", "390", []string{"page", "title-row-docs-store.push-remote"}}},
		},
		{
			name:  "per-state width with a note is no unit",
			check: "- /p/demo/mocks/01.html, down, `390px` (phone), parts: a",
		},
		{
			name:  "old two-line form",
			check: "- Mock file: `/p/demo/mocks/01.html`\n- States: `hold-phone` at `390px`; `gear` at `1280px`\n- Parts this ticket builds: `strip-spend`, `close-spend`",
			want: []Unit{
				{"/p/demo/mocks/01.html", "hold-phone", "390", []string{"strip-spend", "close-spend"}},
				{"/p/demo/mocks/01.html", "gear", "1280", []string{"strip-spend", "close-spend"}},
			},
		},
		{
			name:  "old prefixes in styling facts beside per-state lines",
			check: "- /p/demo/mocks/01.html, down, 390px, parts: a\n\n### Styling facts\n\n- States: `up` at `390px`\n- Parts this ticket builds: status, dialog",
			want:  []Unit{{"/p/demo/mocks/01.html", "down", "390", []string{"a"}}},
		},
		{
			name:  "old prefixes under a ### heading without per-state lines",
			check: "- Mock file: `/p/demo/mocks/01.html`\n\n### Styling facts\n\n- States: `up` at `390px`\n- Parts this ticket builds: status",
		},
		{
			name:  "old prefixes above any heading beside per-state lines",
			check: "- States: `up` at `390px`\n- Parts this ticket builds: status\n- /p/demo/mocks/01.html, down, 390px, parts: a",
			want:  []Unit{{"/p/demo/mocks/01.html", "down", "390", []string{"a"}}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Units("/p", "## Mock check\n\n"+tc.check+"\n")
			same := slices.EqualFunc(got, tc.want, func(a, b Unit) bool {
				return a.File == b.File && a.State == b.State && a.Width == b.Width && slices.Equal(a.Parts, b.Parts)
			})
			if !same {
				t.Fatalf("units = %+v, want %+v", got, tc.want)
			}
		})
	}
}
