package skilltext

import (
	"os"
	"strings"
	"testing"
)

func TestMockGuideAnchors(t *testing.T) {
	checkAnchors(t, "gx-prototype/MOCK.md",
		"Try the in-app route first (UI.md sub-shape A or B)", "one HTML file",
		"Use a standalone file only when the app cannot run.",
		"computed styles with the real page", "line height, disabled opacity and row heights",
		"built from source only",
		"Find the project's own theme file, fonts, components and icons",
		"Never invent colors, use `system-ui` or guess a font size",
		"Never redraw an icon", "switcher-snippet.html",
		"<style data-mock-inlined>", "That is the only block the helper exempts",
		"`?variant=` param in every project", "The `#v=` hash is only for a standalone file",
		"## In gx",
		"gx/tokens.css", "gx/base.css", "gx/fonts.css", "gx/README.md",
		"uses the app's existing components, or defines new standard ones",
		"A saved look uses fixture data only",
	)
	checkAnchors(t, "gx-prototype/gx/README.md",
		"webui/src/ui/<name>/", "webui/src/gallery/registry.tsx",
		"webui/src/dev/PrototypeSwitcher.tsx", "webui/src/ui/theme.ts",
		"react-icons/lu", "PiNotePencil", "react-icons/pi", "webui/src/design/Composer.tsx",
		"webui/src/page/PageIcon.tsx", "webui/src/shell/SidebarFooter.tsx",
		"Saira and Saira Condensed", "Chakra UI v3", "<style data-mock-inlined>",
	)
	checkAnchors(t, "gx-mock-review/SKILL.md",
		"gx tickets mock clicks", "gx tickets mock repair", "gx tickets mock groups",
		"Never edit product code", "make no commit", "every difference on the state has a proof",
		"gx tickets mock review <project:epic> --open", `"differences": ["<id>"]`,
		`gx tickets show <epic> --section "Spec deviations"`,
		`gx tickets show <epic> --section "Notes for the mock review"`, "Do not open the review data file",
		"repair the state before you write the groups, also when it has parts no ticket lists",
		"Write no group for those differences",
		"When the repair is refused, or a difference has no proof, write the groups as usual",
		"A difference that is only on an unlisted part gets no group",
		"Run the repair with a shell time limit of 600000 ms",
	)
	if strings.Contains(readFile(t, "gx-mock-review/SKILL.md"), "Iteration summaries") {
		t.Error("gx-mock-review/SKILL.md still asks for the iteration summaries")
	}
	// Catalog reuse. The page command must come before ## In gx, so every project reads it.
	head, _, _ := strings.Cut(readFile(t, "gx-prototype/MOCK.md"), "## In gx")
	if !strings.Contains(head, "gx ui page <route>") {
		t.Error("gx-prototype/MOCK.md names the page command only after ## In gx")
	}
	checkAnchors(t, "gx-prototype/MOCK.md",
		"read the project's catalog of shared UI parts", "run `gx ui page <route>` for the page you change",
		"do not draw a new sidebar or app shell", "cannot read the project, read the code",
		"A project with no catalog skips this step",
	)
	checkAnchors(t, "gx-to-tickets/writer.md",
		"**Reused parts** (a ticket that builds a screen)", "name the existing shared parts the screen reuses",
		"project's catalog of shared UI parts", "`gx ui page <route>`",
		"A project with no catalog skips this line",
	)
	checkAnchors(t, "gx-prototype/gx/README.md", "`webui/src/gallery/catalog.ts`")
}

func TestPrototypeStepsWireMockGuide(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/mock-parts.md",
		"## The prototype and the stored mock", "Only in a project with `testutil/gxfixture`",
		"copies the fixture scenario from the prototype branch, never its throwaway server code",
		"is blocked by that ticket",
		"bring the prototype branch up to date with main", "[gx-design](../gx-design/SKILL.md#keeping-the-mock-current)",
		"A difference that a named main commit explains is kept",
		"Only an unexplained difference, or a lost approved part, is a question",
		"`gx mock save <states.json> --out <mock.html> --leave-out <part>,...`", "when parts move between tickets",
		"Never edit a stored mock with CSS",
		"share a mock state with `blocked_by`", "wrappers, borders and dividers included",
		"A state that only a later part can reach", "with links to both mocks",
	)
	checkAnchors(t, "gx-to-tickets/writer.md",
		"**Prototype** (UI ticket, only with `testutil/gxfixture`)", "branch, commit, files and components",
		"the parts the ticket reuses", "(mock-parts.md#the-prototype-and-the-stored-mock)",
	)
	checkAnchors(t, "gx-to-tickets/SKILL.md", "Read [mock-parts.md](mock-parts.md) first")
	checkAnchors(t, "gx-prototype/SKILL.md", "[MOCK.md](MOCK.md)")
	checkAnchors(t, "gx-prototype/UI.md",
		"[MOCK.md](MOCK.md)", "PrototypeSwitcher", "switcher-snippet.html",
		"`?variant=` in every project", "`#v=` is only for a standalone file",
		"[ -d testutil/gxfixture ]", "go run ./testutil/mocklint/cmd <file>...",
		"comparison pairs", "source-only note", "`<style data-mock-inlined>`",
		"the switcher stays and only the variants are dropped",
		"the switcher is dropped too, unless the project keeps a permanent one",
		"up to date with main before every save, and once more when the tickets are created",
		"Write a missing scenario on the prototype branch",
	)
	checkAnchors(t, "gx-design/SKILL.md",
		"from the current app and the decisions so far, before the person approves the look",
		"A difference that a named main commit explains is kept", "with links to both mocks",
		"UI mock follows [MOCK.md](../gx-prototype/MOCK.md)",
	)
	checkAnchors(t, "gx-to-spec/SKILL.md",
		"Missing states go to the person as a small mock update before any ticket exists",
	)
	ui := normalizeSpace(readFile(t, "gx-prototype/UI.md"))
	if strings.Contains(ui, "and the switcher from main") {
		t.Error("gx-prototype/UI.md step 6 still drops the switcher in gx")
	}
	checkAnchors(t, "gx-design/review-rubric.md",
		"each stored mock follow `MOCK.md`", "comparison pairs", "source-only note",
		"clean helper result", "not the design session",
	)
}

func TestMockSampleTextRules(t *testing.T) {
	checkAnchors(t, "gx-prototype/MOCK.md",
		"## Text another program prints", "Mark the element that holds it with the attribute `data-mock-sample`",
		`visible note "Sample text, not final"`, "lists each such text with its source, or the word sample",
		"Unknown wording alone holds no question and files no probe",
	)
	checkAnchors(t, "gx-to-spec/SKILL.md",
		"add a `### Sample texts` block", "no product code matches or parses a sample",
		"never asserted as the program's real wording",
	)
	checkAnchors(t, "gx-design/spec.md", "**Sample text** (the wording of a `data-mock-sample` element")
	checkAnchors(t, "gx-design/review-rubric.md", "a sample with no line in `### Sample texts`")
	checkAnchors(t, "gx-to-tickets/writer.md", "with a `data-mock-sample` element says its text is a sample, not final")
	checkAnchors(t, "gx-to-tickets/fix-tickets.md", "A part or state that holds a `data-mock-sample` element says its text is a sample")
	checkAnchors(t, "gx-ui-check/MOCK-CHECK.md", "A difference in wording inside a `data-mock-sample` element is not a failure")
}

func TestMockGuideGenericOutsideGx(t *testing.T) {
	head, _, found := strings.Cut(readFile(t, "gx-prototype/MOCK.md"), "## In gx")
	if !found {
		t.Fatal("MOCK.md has no ## In gx section")
	}
	bodies := map[string]string{
		"MOCK.md before ## In gx": head,
		"switcher-snippet.html":   readFile(t, "gx-prototype/switcher-snippet.html"),
	}
	for name, body := range bodies {
		for _, bad := range []string{"gx/", "webui/", "tokens.css", "base.css", "fonts.css", "--chakra", "Chakra", "Saira", "react-icons"} {
			if strings.Contains(body, bad) {
				t.Errorf("%s names gx-specific %q", name, bad)
			}
		}
	}
}

func TestNoGxMockSkill(t *testing.T) {
	if _, err := os.Stat("gx-mock"); !os.IsNotExist(err) {
		t.Errorf("skills/gx-mock must not exist (stat err: %v)", err)
	}
}

func TestMockGuidanceSwitcherSnippet(t *testing.T) {
	const path = "gx-prototype/switcher-snippet.html"
	checkAnchors(t, path,
		`class="mk-sw"`, `class="prev"`, `class="next"`, `class="mk-label"`,
		`<b>`, `<small>`, `class="mk-tag"`, `>MOCK<`,
		"min-width:48px", "min-height:48px", "calc(100vw - 16px)", "safe-area-inset-bottom",
		"#v=", "data-v", "data-name", "isContentEditable", "location.replace('#v='",
	)
	text := readFile(t, path)
	for _, gone := range []string{"var(--", "data-sw", ".seg", "#pick", "/Users/", ".scratch", ".local/share/gx"} {
		if strings.Contains(text, gone) {
			t.Errorf("%s still has %q", path, gone)
		}
	}
}
