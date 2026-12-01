// Package skills holds gx's canonical, installable skill bundle (see
// gx.md) and validates it: metadata, invocation policy, relative
// references between bundle files, and a representative generated ticket
// against gx's real ticket validator. bundle.go embeds this directory's
// non-Go files into the gx binary.
package skills

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/skills/skilltext"
	"github.com/elentok/gx/tickets/schema"
	"gopkg.in/yaml.v3"
)

// requiredFiles are every file the bundle's relative references and the
// README's layout diagram promise exist.
var requiredFiles = []string{
	"gx.md",
	"gx-local-tracker.md",
	"gx-tracker-epics.md",
	"gx-tracker-follow-ups.md",
	"gx-tracker-forking.md",
	"gx-tracker-maps.md",
	"gx-tracker-questions.md",
	"gx-tracker-repair.md",
	"gx-failing-tests.md",
	"gx-flake-tickets.md",
	"gx-handoff.md",
	"gx-ticket-writing.md",
	"gx-ticket-sizing.md",
	"gx-test-guidelines/SKILL.md",
	"gx-go-tests/SKILL.md",
	"gx-vitest-tests/SKILL.md",
	"gx-to-tickets/SKILL.md",
	"gx-to-tickets/LICENSE",
	"gx-to-tickets/README.md",
	"gx-to-tickets/premises.md",
	"gx-to-tickets/prefactor-tickets.md",
	"gx-to-tickets/wide-refactors.md",
	"gx-to-tickets/quiz-format.md",
	"gx-to-tickets/verify-planning.md",
	"gx-to-tickets/fix-tickets.md",
	"gx-tdd/SKILL.md",
	"gx-tdd/tests.md",
	"gx-tdd/mocking.md",
	"gx-tdd/LICENSE",
	"gx-tdd/README.md",
	"gx-implement/SKILL.md",
	"gx-implement/LICENSE",
	"gx-implement/README.md",
	"gx-resolving-merge-conflicts/SKILL.md",
	"gx-resolving-merge-conflicts/LICENSE",
	"gx-resolving-merge-conflicts/README.md",
	"gx-investigate/SKILL.md",
	"gx-investigate/gotchas.md",
	"gx-implement/agents/openai.yaml",
	"gx-cleanup/SKILL.md",
	"gx-cleanup/agents/openai.yaml",
	"gx-merge/SKILL.md",
	"gx-merge/agents/openai.yaml",
	"gx-code-review/SKILL.md",
	"gx-code-review/agents/openai.yaml",
	"gx-changelog/SKILL.md",
	"gx-bump/SKILL.md",
	"gx-bump/agents/openai.yaml",
	"gx-one-off/SKILL.md",
	"gx-one-off/agents/openai.yaml",
	"gx-evolve/SKILL.md",
	"gx-evolve/agents/openai.yaml",
	"gx-triage-follow-ups/SKILL.md",
	"gx-triage-follow-ups/agents/openai.yaml",
	"gx-triage-follow-ups/old-epic-backlogs.txt",
	"gx-gopls/SKILL.md",
	"gx-playwright-cli/SKILL.md",
	"gx-playwright-cli/README.md",
	"gx-playwright-cli/references/element-attributes.md",
	"gx-playwright-cli/references/playwright-tests.md",
	"gx-playwright-cli/references/request-mocking.md",
	"gx-playwright-cli/references/running-code.md",
	"gx-playwright-cli/references/session-management.md",
	"gx-playwright-cli/references/spec-driven-testing.md",
	"gx-playwright-cli/references/storage-state.md",
	"gx-playwright-cli/references/test-generation.md",
	"gx-playwright-cli/references/tracing.md",
	"gx-playwright-cli/references/video-recording.md",
	"gx-design/SKILL.md",
	"gx-design/agents/openai.yaml",
	"gx-promote-to-design/SKILL.md",
	"gx-promote-to-design/agents/openai.yaml",
	"gx-fork/SKILL.md",
	"gx-fork/agents/openai.yaml",
	"gx-start-design/SKILL.md",
	"gx-start-design/agents/openai.yaml",
	"gx-initiative/SKILL.md",
	"gx-initiative/agents/openai.yaml",
	"gx-follow-up/SKILL.md",
	"gx-grilling/SKILL.md",
	"gx-grilling/LICENSE",
	"gx-grilling/README.md",
	"gx-grilling/agents/openai.yaml",
	"gx-domain-modeling/SKILL.md",
	"gx-domain-modeling/ADR-FORMAT.md",
	"gx-domain-modeling/GLOSSARY-FORMAT.md",
	"gx-domain-modeling/LICENSE",
	"gx-domain-modeling/README.md",
	"gx-domain-modeling/agents/openai.yaml",
	"gx-unslop/SKILL.md",
	"gx-unslop/LICENSE",
	"gx-unslop/README.md",
	"gx-research/SKILL.md",
	"gx-research/LICENSE",
	"gx-research/README.md",
	"gx-research/agents/openai.yaml",
	"gx-prototype/SKILL.md",
	"gx-prototype/LOGIC.md",
	"gx-prototype/UI.md",
	"gx-prototype/switcher-snippet.html", "gx-prototype/gx/tokens.css", "gx-prototype/gx/base.css", "gx-prototype/gx/fonts.css", "gx-prototype/gx/save-route-to-html.js", "gx-prototype/MOCK.md", "gx-prototype/gx/README.md",
	"gx-prototype/LICENSE",
	"gx-prototype/README.md",
	"gx-prototype/agents/openai.yaml",
	"gx-pwa/SKILL.md",
	"gx-wayfinder/SKILL.md",
	"gx-wayfinder/LICENSE",
	"gx-wayfinder/README.md",
	"gx-wayfinder/agents/openai.yaml",
	"gx-to-spec/SKILL.md",
	"gx-to-spec/LICENSE",
	"gx-to-spec/README.md",
	"gx-to-spec/agents/openai.yaml",
	"gx-thermo-nuclear-code-quality-review/SKILL.md",
	"gx-thermo-nuclear-code-quality-review/LICENSE",
	"gx-thermo-nuclear-code-quality-review/README.md",
	"gx-thermo-nuclear-code-quality-review/agents/openai.yaml",
	"gx-test-review/SKILL.md",
	"gx-test-review/agents/openai.yaml",
	"gx-code-reviewer/SKILL.md",
	"gx-code-reviewer/LICENSE",
	"gx-code-reviewer/README.md",
	"gx-code-reviewer/agents/openai.yaml",
	"gx-silent-failure-hunter/SKILL.md",
	"gx-silent-failure-hunter/LICENSE",
	"gx-silent-failure-hunter/README.md",
	"gx-silent-failure-hunter/agents/openai.yaml",
	"gx-type-design-analyzer/SKILL.md",
	"gx-type-design-analyzer/LICENSE",
	"gx-type-design-analyzer/README.md",
	"gx-type-design-analyzer/agents/openai.yaml",
	"gx-comment-analyzer/SKILL.md",
	"gx-comment-analyzer/LICENSE",
	"gx-comment-analyzer/README.md",
	"gx-comment-analyzer/agents/openai.yaml",
	"gx-pr-test-analyzer/SKILL.md",
	"gx-pr-test-analyzer/LICENSE",
	"gx-pr-test-analyzer/README.md",
	"gx-pr-test-analyzer/agents/openai.yaml",
	"gx-security-review/SKILL.md",
	"gx-security-review/LICENSE",
	"gx-security-review/README.md",
	"gx-security-review/agents/openai.yaml",
	"gx-verify/SKILL.md",
	"gx-verify-epic/SKILL.md",
	"gx-verify-epic/agents/openai.yaml",
	"gx-ci-fix/SKILL.md",
	"gx-ci-fix/agents/openai.yaml",
	"gx-pr-text/SKILL.md",
	"gx-pr-text/agents/openai.yaml",
	"gx-playwright-tests/SKILL.md",
	"gx-ui-check/SKILL.md",
	"gx-ui-check/MOCK-CHECK.md",
	"gx-ui-check/FIXTURE.md",
}

func TestBundleRequiredFilesPresent(t *testing.T) {
	for _, rel := range requiredFiles {
		if _, err := os.Stat(rel); err != nil {
			t.Errorf("required bundle file %s: %v", rel, err)
		}
	}
}

// TestEmbeddedBundleContainsRequiredFiles verifies the embedded bundle
// boundary (Bundle, via BundleFiles) - not just the files on disk - carries
// every canonical runtime file, so a release/Homebrew/go-install/local build
// all ship the same content.
func TestEmbeddedBundleContainsRequiredFiles(t *testing.T) {
	got, err := BundleFiles()
	if err != nil {
		t.Fatalf("BundleFiles: %v", err)
	}
	want := append([]string{}, requiredFiles...)
	sort.Strings(want)
	sort.Strings(got)
	if len(got) != len(want) {
		t.Fatalf("BundleFiles() = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("BundleFiles() = %v, want %v", got, want)
			break
		}
	}
}

// TestEmbeddedBundleIncludesEverySkillDir guards bundle.go's //go:embed
// directive directly against the skills/ directory on disk, rather than
// against requiredFiles (a hand-maintained list that can itself go stale -
// exactly what let gx-code-review ship installable on disk but absent from
// Bundle, since //go:embed silently omits any path not named in the
// directive).
func TestEmbeddedBundleIncludesEverySkillDir(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("reading skills/: %v", err)
	}
	got, err := BundleFiles()
	if err != nil {
		t.Fatalf("BundleFiles: %v", err)
	}
	embedded := make(map[string]bool)
	for _, f := range got {
		embedded[strings.SplitN(f, "/", 2)[0]] = true
	}
	for _, e := range entries {
		if !e.IsDir() || e.Name() == goPackageDir {
			continue
		}
		if !embedded[e.Name()] {
			t.Errorf("skill directory %q exists on disk but isn't embedded in Bundle; add it to bundle.go's //go:embed directive", e.Name())
		}
	}
}

// skillFrontmatter is the subset of SKILL.md frontmatter this test cares
// about: the metadata Claude's skill picker reads, and the invocation-policy
// flag (see gx.md's "Invocation policy" section).
type skillFrontmatter struct {
	Name                   string `yaml:"name"`
	Description            string `yaml:"description"`
	DisableModelInvocation bool   `yaml:"disable-model-invocation"`
}

// parseFrontmatter extracts and unmarshals the "---" delimited YAML block at
// the top of a skill/ticket file, mirroring tickets/schema's own frontmatter
// convention (see gx-local-tracker.md).
func parseFrontmatter(t *testing.T, raw string) skillFrontmatter {
	t.Helper()
	lines := strings.Split(raw, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		t.Fatalf("file has no opening frontmatter delimiter")
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end == -1 {
		t.Fatalf("file has no closing frontmatter delimiter")
	}
	var fm skillFrontmatter
	if err := yaml.Unmarshal([]byte(strings.Join(lines[1:end], "\n")), &fm); err != nil {
		t.Fatalf("parsing frontmatter: %v", err)
	}
	return fm
}

// wantInvocationPolicy is each skill's expected disable-model-invocation
// value, per gx.md's "Invocation policy" section: gx-implement is
// explicit-invoke only (claiming/implementing a ticket should never trigger
// on the model's own reading of a conversation); gx-to-tickets, gx-tdd,
// gx-resolving-merge-conflicts, gx-investigate, gx-changelog, and gx-follow-up
// are left model-invocable (gx-bump invokes gx-changelog as a sub-agent;
// other skills call gx-follow-up).
var wantInvocationPolicy = map[string]bool{
	"gx-to-tickets":                false,
	"gx-tdd":                       false,
	"gx-test-guidelines":           false,
	"gx-go-tests":                  false,
	"gx-vitest-tests":              false,
	"gx-implement":                 true,
	"gx-resolving-merge-conflicts": false,
	"gx-investigate":               false,
	"gx-playwright-cli":            false,
	"gx-gopls":                     false,
	"gx-cleanup":                   true,
	"gx-merge":                     true,
	"gx-code-review":               true,
	"gx-changelog":                 false,
	"gx-bump":                      true,
	"gx-one-off":                   true,
	"gx-evolve":                    true,
	"gx-triage-follow-ups":         true,
	"gx-design":                    true,
	"gx-promote-to-design":         true,
	"gx-fork":                      true,
	"gx-start-design":              true,
	"gx-initiative":                true,
	"gx-follow-up":                 false,
	"gx-grilling":                  false,
	"gx-domain-modeling":           false,
	"gx-unslop":                    false,
	"gx-research":                  false,
	"gx-prototype":                 false,
	"gx-wayfinder":                 true,
	"gx-to-spec":                   true,

	"gx-thermo-nuclear-code-quality-review": true,
	"gx-test-review":                        true,
	"gx-code-reviewer":                      true,
	"gx-silent-failure-hunter":              true,
	"gx-type-design-analyzer":               true,
	"gx-comment-analyzer":                   true,
	"gx-pr-test-analyzer":                   true,
	"gx-security-review":                    true,
	"gx-verify":                             false,
	"gx-verify-epic":                        true,
	"gx-ci-fix":                             true,
	"gx-pr-text":                            true,
	"gx-ui-check":                           false,
	"gx-playwright-tests":                   false,
}

func TestSkillMetadataAndInvocationPolicy(t *testing.T) {
	for name, wantDisabled := range wantInvocationPolicy {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(name, "SKILL.md")
			fm := parseFrontmatter(t, readFile(t, path))
			if fm.Name != name {
				t.Errorf("frontmatter name = %q, want %q", fm.Name, name)
			}
			if strings.TrimSpace(fm.Description) == "" {
				t.Errorf("frontmatter description is empty")
			}
			if fm.DisableModelInvocation != wantDisabled {
				t.Errorf("disable-model-invocation = %v, want %v", fm.DisableModelInvocation, wantDisabled)
			}
		})
	}
}

// TestManualSkillsHaveCodexInvocationPolicy: Codex ignores
// disable-model-invocation and reads agents/openai.yaml instead, so every
// manual skill needs that file and no model-invocable skill may disable it.
func TestManualSkillsHaveCodexInvocationPolicy(t *testing.T) {
	for name, disabled := range wantInvocationPolicy {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join(name, "agents", "openai.yaml"))
			if os.IsNotExist(err) && !disabled {
				return
			}
			if err != nil {
				t.Fatalf("read agents/openai.yaml: %v", err)
			}
			var cfg struct {
				Policy struct {
					AllowImplicitInvocation *bool `yaml:"allow_implicit_invocation"`
				} `yaml:"policy"`
			}
			if err := yaml.Unmarshal(data, &cfg); err != nil {
				t.Fatalf("parse agents/openai.yaml: %v", err)
			}
			got := cfg.Policy.AllowImplicitInvocation
			if disabled && (got == nil || *got) {
				t.Errorf("allow_implicit_invocation = %v, want false", got)
			}
			if !disabled && got != nil && !*got {
				t.Errorf("allow_implicit_invocation = false on a model-invocable skill")
			}
		})
	}
}

// relativeLinkRe finds markdown links to a relative .md file, e.g.
// "[gx-local-tracker.md](../gx-local-tracker.md)" — not an http(s) link.
var relativeLinkRe = regexp.MustCompile(`\]\(([^)]+\.md)\)`)

// stripFencedBlocks drops fenced code blocks: links in them are examples for
// the reader's own repo (vendored skills such as gx-domain-modeling carry
// some), not references into the bundle.
func stripFencedBlocks(s string) string {
	var kept []string
	inFence := false
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if !inFence {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

func TestRelativeReferencesResolve(t *testing.T) {
	bundleFiles := append([]string{}, requiredFiles...)
	for _, rel := range bundleFiles {
		raw := stripFencedBlocks(readFile(t, rel))
		dir := filepath.Dir(rel)
		for _, m := range relativeLinkRe.FindAllStringSubmatch(raw, -1) {
			target := m[1]
			if strings.Contains(target, "://") {
				continue
			}
			resolved := filepath.Join(dir, target)
			if _, err := os.Stat(resolved); err != nil {
				t.Errorf("%s: relative reference %q does not resolve (%s): %v", rel, target, resolved, err)
			}
		}
	}
}

// retiredTrackerTerms are the tracker vocabulary the lifecycle contract and
// the pause rename removed: the `children` frontmatter
// field (fork descendants are derived from `parent` alone), the statuses the
// loader no longer accepts, and `isHumanClearable`'s old name (now
// `isPaused`). A skill file naming any of them hands an agent an instruction
// that produces a ticket gx itself rejects, so the bundle bans them
// outright — including in prose, where a historical mention has to be
// reworded rather than quoted verbatim.
//
// "agent_status:" is the narrowed form of the field-name ban: a bare
// substring ban on "agent_status" would break the docs whose job is to
// describe herdr's own pane-status field of that name. Requiring the
// trailing colon catches the frontmatter-style mistake (`agent_status:` as a
// YAML key) while leaving “ `agent_status` “ in prose and quoted JSON
// payloads (`"agent_status": "blocked"`, where the colon follows a quote,
// not the bare word) writable.
var retiredTrackerTerms = []string{
	"--children",
	"children:",
	"needs-triage",
	"ready-for-agent",
	"ready-for-human",
	"needs-info",
	"needs-attention",
	"isHumanClearable",
	"agent_status:",
}

func TestBundleDropsRetiredTrackerTerms(t *testing.T) {
	for _, rel := range bundleMarkdownFiles(t) {
		raw := readFile(t, rel)
		for _, term := range retiredTrackerTerms {
			if strings.Contains(raw, term) {
				t.Errorf("%s mentions retired tracker term %q", rel, term)
			}
		}
	}
}

var (
	slashCallRe     = regexp.MustCompile("(?m)(?:^|\\s)[(`'\"]?/([a-z][a-z0-9-]*)(?:[\\s)`'\".,;:]|$)")
	skillToolCallRe = regexp.MustCompile(`Skill\(|skill:\s*"([^"]+)"`)
	skillLinkRe     = regexp.MustCompile(`\]\(([^)]*SKILL\.md)\)`)
)

// notSkillCalls are slash tokens that are not skill invocations.
var notSkillCalls = map[string]bool{
	// Claude Code built-in commands.
	"clear": true, "new": true, "compact": true,
	// The spec names these as ticket types, so they stay mentionable.
	"grilling": true, "research": true, "prototype": true,
	// Placeholders in prose ("an explicit `/command`", "a `/name` invocation").
	"command": true, "name": true,
	// Route paths in example code and quotes (UI.md, mocking.md).
	"orders": true, "settings": true,
}

// outsideBundleCalls returns every call in text (a file at rel) to a skill
// that is not in bundleSkills: a `/name` invocation, a Skill-tool call, or a
// relative SKILL.md link leaving the bundle.
func outsideBundleCalls(rel, text string, bundleSkills map[string]bool) []string {
	var bad []string
	for _, m := range slashCallRe.FindAllStringSubmatch(text, -1) {
		if !bundleSkills[m[1]] && !notSkillCalls[m[1]] {
			bad = append(bad, "/"+m[1])
		}
	}
	for _, m := range skillToolCallRe.FindAllStringSubmatch(text, -1) {
		if !bundleSkills[m[1]] {
			bad = append(bad, m[0])
		}
	}
	for _, m := range skillLinkRe.FindAllStringSubmatch(text, -1) {
		if strings.Contains(m[1], "://") {
			continue
		}
		resolved := filepath.ToSlash(filepath.Join(filepath.Dir(rel), m[1]))
		if strings.HasPrefix(resolved, "..") || !bundleSkills[strings.SplitN(resolved, "/", 2)[0]] {
			bad = append(bad, m[1])
		}
	}
	return bad
}

func bundleSkillNames(t *testing.T) map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("reading bundle dir: %v", err)
	}
	names := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() && e.Name() != goPackageDir {
			names[e.Name()] = true
		}
	}
	return names
}

func TestBundleCallsStayInsideBundle(t *testing.T) {
	names := bundleSkillNames(t)
	for _, rel := range bundleMarkdownFiles(t) {
		for _, call := range outsideBundleCalls(rel, readFile(t, rel), names) {
			t.Errorf("%s calls a skill outside the bundle: %s", rel, call)
		}
	}
}

func TestOutsideBundleCallGuardCatchesBadInput(t *testing.T) {
	names := map[string]bool{"gx-tdd": true}
	for _, text := range []string{
		"Run `/wayfinder` first.",
		"Use /wayfinder to plan.",
		`Skill(skill: "wayfinder")`,
		"See [x](../wayfinder/SKILL.md).",
		"```\n/wayfinder\n```",
		"```\nSkill(skill: \"wayfinder\")\n```",
	} {
		if len(outsideBundleCalls("gx-tdd/SKILL.md", text, names)) == 0 {
			t.Errorf("guard missed %q", text)
		}
	}
	for _, text := range []string{
		"Run `/gx-tdd`, `/clear` or /compact.",
		"[x](../gx-tdd/SKILL.md)",
		"see background_task.go/the loop",
		"https://example.com/orders and paused/zero-commit",
	} {
		if got := outsideBundleCalls("gx-tdd/SKILL.md", text, names); len(got) != 0 {
			t.Errorf("guard flagged %q: %v", text, got)
		}
	}
}

var conflictMarkerRe = regexp.MustCompile(`(?m)^(<{7}( |$)|={7}$|>{7}( |$))`)

func TestBundleHasNoConflictMarkers(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if conflictMarkerRe.Match([]byte(readFile(t, path))) {
			t.Errorf("%s has a git conflict marker", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking skills: %v", err)
	}
	if !conflictMarkerRe.MatchString("a\n<<<<<<< HEAD\nb") {
		t.Error("conflict marker regex missed a marker")
	}
}

// manifestSkills returns the skill name of every row in the JSON manifest.
func manifestSkills(t *testing.T, manifest string) map[string]bool {
	t.Helper()
	var parsed []struct {
		Skill string `json:"skill"`
	}
	if err := json.Unmarshal([]byte(manifest), &parsed); err != nil {
		t.Fatalf("manifest is not valid JSON: %v", err)
	}
	rows := map[string]bool{}
	for _, r := range parsed {
		rows[r.Skill] = true
	}
	return rows
}

// unlistedVendoredSkills returns the skill directories that carry a LICENSE
// but have no manifest row. The sync script skips such skills silently.
func unlistedVendoredSkills(t *testing.T, manifest string) []string {
	t.Helper()
	// gx-resolving-merge-conflicts is gx's own skill: it has a LICENSE but no
	// upstream to sync from.
	exempt := map[string]bool{"gx-resolving-merge-conflicts": true}
	rows := manifestSkills(t, manifest)
	var missing []string
	for name := range bundleSkillNames(t) {
		if _, err := os.Stat(filepath.Join(name, "LICENSE")); err != nil || exempt[name] || rows[name] {
			continue
		}
		missing = append(missing, name)
	}
	sort.Strings(missing)
	return missing
}

func TestEveryVendoredSkillHasManifestRow(t *testing.T) {
	manifest, err := os.ReadFile(filepath.Join("..", "scripts", "vendored-skills.json"))
	if err != nil {
		t.Fatalf("reading manifest: %v", err)
	}
	for _, name := range unlistedVendoredSkills(t, string(manifest)) {
		t.Errorf("%s has a LICENSE but no row in scripts/vendored-skills.json", name)
	}

	// Dropping a row must be caught. The manifest has one row per line.
	var kept []string
	for _, line := range strings.Split(string(manifest), "\n") {
		if !strings.Contains(line, `"skill": "gx-tdd"`) {
			kept = append(kept, line)
		}
	}
	got := unlistedVendoredSkills(t, strings.Join(kept, "\n"))
	if len(got) != 1 || got[0] != "gx-tdd" {
		t.Errorf("removing the gx-tdd row reported %v, want [gx-tdd]", got)
	}
}

// retiredSectionHeading is the old question heading. It is built from two
// pieces so this guard does not itself carry the old word.
const retiredSectionHeading = "Needs" + " Answer"

// TestBundleHasNoRetiredSectionWrite pins that no skill tells an agent to
// pause by hand-writing the retired sections; `gx tickets ask` is the one route.
func TestBundleHasNoRetiredSectionWrite(t *testing.T) {
	banned := regexp.MustCompile(`gx tickets section [^\n]*"?(` + retiredSectionHeading + `|Handoff)|write (the )?` + "`## (" + retiredSectionHeading + "|Handoff)`")
	for _, rel := range bundleMarkdownFiles(t) {
		if loc := banned.FindString(readFile(t, rel)); loc != "" {
			t.Errorf("%s still instructs the section write: %q", rel, loc)
		}
	}
}

// TestBundleHasNoRetiredPauseWords pins the Paused rename: no skill file uses
// any form of the three retired verbs. gx-investigate's old-words section is
// the one place that names them, so a reader can map an old log line to the
// new word. The roots are split so this guard does not carry the old words.
func TestBundleHasNoRetiredPauseWords(t *testing.T) {
	roots := []string{"la" + "nd", "dra" + "in", "pa" + "rk", "unpa" + "rk"}
	retired := regexp.MustCompile(`(?i)\b(` + strings.Join(roots, `\w*|`) + `\w*)`)
	oldWords := regexp.MustCompile(`(?s)<!-- old-words:begin -->.*?<!-- old-words:end -->`)
	for _, rel := range bundleMarkdownFiles(t) {
		raw := oldWords.ReplaceAllString(readFile(t, rel), "")
		if loc := retired.FindString(raw); loc != "" {
			t.Errorf("%s still uses the retired word %q", rel, loc)
		}
	}
	if !oldWords.MatchString(readFile(t, "gx-investigate/SKILL.md")) {
		t.Error("gx-investigate/SKILL.md lost its old-words section")
	}
}

// TestTrackerAnnounceAndStopUsesAsk pins that the tracker teaches `gx tickets
// ask` and no longer tells an agent to hand-write the retired pause sections.
func TestTrackerAnnounceAndStopUsesAsk(t *testing.T) {
	raw := readFile(t, "gx-local-tracker.md")
	for _, want := range []string{
		"gx tickets ask",
		"gx tickets answer",
		"gx tickets log",
		"Pause rounds",
		"Never use the AskUserQuestion tool. To ask a person, run `gx tickets ask`.",
		"After `gx tickets ask`, end your turn. The person's reply reaches you as a new message, in this session or in a fresh one that starts from your handoff. If the reply leaves anything unclear, or you need more, run `gx tickets ask` again. Never end a turn with a question in plain text and no `ask` call. No one is told, and the ticket stalls.",
		"Retry `ask` after a minute and do not end your turn",
	} {
		if !strings.Contains(raw, want) {
			t.Errorf("gx-local-tracker.md does not contain %q", want)
		}
	}
	for _, banned := range []string{
		"write a `## " + retiredSectionHeading + "` section",
		"Write a **`## " + retiredSectionHeading + "`**",
		"Write a **`## Handoff`**",
		"Answering is one edit",
	} {
		if strings.Contains(raw, banned) {
			t.Errorf("gx-local-tracker.md still says %q", banned)
		}
	}
}

// TestTrackerEqualsGXSystemPrompt pins that the tracker's marked block is
// byte-for-byte the constant gx appends to every loop agent's system prompt.
func TestTrackerEqualsGXSystemPrompt(t *testing.T) {
	raw := readFile(t, "gx-local-tracker.md")
	block := regexp.MustCompile(`(?s)<!-- gx-system-prompt:begin -->\n(.*?)\n<!-- gx-system-prompt:end -->`).FindStringSubmatch(raw)
	if block == nil {
		t.Fatal("gx-local-tracker.md has no gx-system-prompt block")
	}
	if block[1] != harness.GXSystemPrompt {
		t.Errorf("tracker block differs from harness.GXSystemPrompt\ntracker:\n%s\nconstant:\n%s", block[1], harness.GXSystemPrompt)
	}
}

// TestInvestigateUnattendedVerbs pins that the unattended gx-investigate grant
// is the matched entry's verbs and nothing else: a fixed list in the skill
// would block an entry's own verbs (R3's merge) or grant ones it doesn't list.
func TestInvestigateUnattendedVerbs(t *testing.T) {
	raw := readFile(t, "gx-investigate/SKILL.md")
	block := regexp.MustCompile(`(?s)<unattended-verbs>(.*?)</unattended-verbs>`).FindStringSubmatch(raw)
	if block == nil {
		t.Fatal("gx-investigate/SKILL.md has no <unattended-verbs> block")
	}
	var allowed, never string
	var cur *string
	for line := range strings.SplitSeq(block[1], "\n") {
		switch {
		case strings.HasPrefix(line, "- allowed:"):
			cur = &allowed
		case strings.HasPrefix(line, "- never:"):
			cur = &never
		case !strings.HasPrefix(line, "  "):
			cur = nil
		}
		if cur != nil {
			*cur += strings.TrimSpace(line) + " "
		}
	}
	if !strings.Contains(allowed, "matched entry lists in its `verbs`") {
		t.Errorf("allowed bullet must defer to the matched entry's verbs: %q", allowed)
	}
	if !strings.Contains(allowed, "`gx-follow-up` skill (target `gx`, `unattended`)") {
		t.Errorf("allowed bullet must always grant filing via gx-follow-up: %q", allowed)
	}
	for _, verb := range []string{"pause", "relaunch"} {
		if strings.Contains(allowed, "`"+verb+"`") {
			t.Errorf("allowed bullet pins a fixed verb %q: %q", verb, allowed)
		}
	}
	if !strings.Contains(never, "any other verb the matched entry does not list") {
		t.Errorf("never bullet must forbid every unlisted verb: %q", never)
	}
}

// TestResolveFollowUpsUsesMovedAddress pins that the skill tells the agent to
// use the address `move` prints: a move renumbers, so the pre-move address
// targets nothing.
func TestResolveFollowUpsUsesMovedAddress(t *testing.T) {
	raw := readFile(t, "gx-triage-follow-ups/SKILL.md")
	if !strings.Contains(raw, "A move renumbers the ticket.") {
		t.Error("skill must explain that a move renumbers the ticket")
	}
	for line := range strings.SplitSeq(raw, "\n") {
		if strings.Contains(line, "<addr> --type") || strings.Contains(line, "<addr> --blocked-by") ||
			strings.Contains(line, "section <addr> Question") {
			t.Errorf("post-move step uses the pre-move address: %q", line)
		}
	}
}

// TestFollowUpTriggersAndNeverAsksUnattended pins what lets the model reach
// for gx-follow-up (the trigger phrases) and what keeps an unattended caller
// from stalling on a question nobody can answer.
func TestFollowUpTriggersAndNeverAsksUnattended(t *testing.T) {
	raw := readFile(t, "gx-follow-up/SKILL.md")
	desc := parseFrontmatter(t, raw).Description
	for _, phrase := range []string{"create a follow-up", "file a follow-up", "add a follow-up"} {
		if !strings.Contains(desc, phrase) {
			t.Errorf("description must name trigger phrase %q: %q", phrase, desc)
		}
	}
	if !strings.Contains(raw, "Unattended, it never asks.") {
		t.Error("skill must state it never asks when unattended")
	}
}

// TestFollowUpFilesRegressionAfterArchiveDate pins that a repeating flake is
// not dropped for matching an archived duplicate or obsolete ticket.
func TestFollowUpFilesRegressionAfterArchiveDate(t *testing.T) {
	raw := normalizeSpace(readFile(t, "gx-follow-up/SKILL.md"))
	for _, phrase := range []string{
		"An archived `duplicate` or `obsolete` ticket",
		"dated after the archive date",
		"file a regression",
		"cites no date → drop it",
		"`--query",
	} {
		if !strings.Contains(raw, normalizeSpace(phrase)) {
			t.Errorf("gx-follow-up must contain %q", phrase)
		}
	}
}

// TestCodeReviewDefinesDeferred pins the verdict that routes a finding to
// gx-follow-up instead of a fix ticket in the epic, and that a finding
// resolved by amending the spec or docs is deferred, not rejected: a
// rejection files nothing, so the spec stayed wrong.
func TestCodeReviewDefinesDeferred(t *testing.T) {
	raw := normalizeSpace(readFile(t, "gx-code-review/SKILL.md"))
	for _, want := range []string{
		"**deferred** — real, but not worth fixing in this epic",
		"Never reject a finding whose reason is to amend the spec or docs",
	} {
		if !strings.Contains(raw, normalizeSpace(want)) {
			t.Errorf("gx-code-review must contain %q", want)
		}
	}
}

// TestCodeReviewReadsQualitySkillsByPath pins that quality subagents Read the
// configured skill's SKILL.md: the default one sets disable-model-invocation,
// so the Skill tool never lists it and the axis silently degraded.
func TestCodeReviewReadsQualitySkillsByPath(t *testing.T) {
	raw := readFile(t, "gx-code-review/SKILL.md")
	if strings.Contains(raw, "Skill(skill:") {
		t.Error("gx-code-review must not tell subagents to invoke review skills via the Skill tool")
	}
	for _, want := range []string{"`SKILL.md`", "gx tickets ask"} {
		if !strings.Contains(raw, want) {
			t.Errorf("gx-code-review must name %s", want)
		}
	}
	// The review bundle is the only resolver, so the skill names no lookup root.
	for _, lookup := range []string{"skills/<name>/SKILL.md", "../<name>/SKILL.md", "~/.claude/skills"} {
		if strings.Contains(raw, lookup) {
			t.Errorf("gx-code-review must not look review skills up at %s", lookup)
		}
	}
}

// toolWordingExempt names the top-level files TestBundleToolWording skips, with
// the reason. Every other markdown file in the bundle names tools by plain
// phrase, with the Claude tool only inside parentheses or the tool table.
var toolWordingExempt = map[string]string{
	"LICENSE":   "licence text, not agent instructions",
	"README.md": "human-facing bundle readme",
}

var (
	parenText       = regexp.MustCompile(`\([^()]*\)`)
	bashTimeoutText = regexp.MustCompile(`Bash\s+` + "`" + `timeout:`)
)

// stripToolNames drops the "## Tool names" section and parenthesised text.
func stripToolNames(raw string) string {
	if i := strings.Index(raw, "## Tool names"); i >= 0 {
		rest := raw[i+len("## Tool names"):]
		if j := strings.Index(rest, "\n## "); j >= 0 {
			raw = raw[:i] + rest[j:]
		} else {
			raw = raw[:i]
		}
	}
	return parenText.ReplaceAllString(raw, "")
}

// TestBundleToolWording pins that skill prose uses neutral tool phrases, and
// that the tracker holds the one table mapping each phrase to a tool.
func TestBundleToolWording(t *testing.T) {
	banned := []string{"`Read`", "`Edit`", "`Write`", "TaskStop", "ToolSearch",
		"run_in_background", `isolation: "worktree"`, "Skill tool", "`Agent`"}
	for _, rel := range bundleMarkdownFiles(t) {
		if toolWordingExempt[filepath.Base(rel)] != "" && filepath.Dir(rel) == "." {
			continue
		}
		got := stripToolNames(readFile(t, rel))
		for _, b := range banned {
			if strings.Contains(got, b) {
				t.Errorf("%s names %s outside parentheses and the Tool names table", rel, b)
			}
		}
		if bashTimeoutText.MatchString(got) {
			t.Errorf("%s names the Bash timeout field outside parentheses", rel)
		}
	}

	tracker := readFile(t, "gx-local-tracker.md")
	i := strings.Index(tracker, "\n## Tool names")
	if i < 0 {
		t.Fatal("gx-local-tracker.md needs a ## Tool names section")
	}
	if b := strings.Index(tracker, "<!-- gx-system-prompt:begin -->"); i > b {
		t.Error("## Tool names must sit before the system-prompt block")
	}
	section := tracker[i+1:]
	if j := strings.Index(section[3:], "\n## "); j >= 0 {
		section = section[:j+3]
	}
	for _, phrase := range []string{"file read", "file edit", "file write", "shell call",
		"start a subagent", "stop a background shell", "load a deferred tool",
		"run in the background", "ask a person"} {
		if !strings.Contains(section, "| "+phrase+" |") {
			t.Errorf("Tool names table needs a row for %q", phrase)
		}
	}
}

// TestInvestigateNamesCodexSessionLookup pins that gx-investigate points at the
// Codex rollout path and the doctor command, not only Claude's transcripts.
func TestInvestigateNamesCodexSessionLookup(t *testing.T) {
	raw := readFile(t, "gx-investigate/SKILL.md")
	for _, want := range []string{"gx codex doctor", "sessions/", "rollout-"} {
		if !strings.Contains(raw, want) {
			t.Errorf("gx-investigate/SKILL.md must name %q", want)
		}
	}
}

// TestInvestigateSearchesGotchas pins that gx-investigate has agents search the
// long gotchas list instead of reading all of it.
func TestInvestigateSearchesGotchas(t *testing.T) {
	raw := skilltext.NormalizeSpace(readFile(t, "gx-investigate/SKILL.md"))
	for _, want := range []string{"`rg -i`", "[gotchas.md](gotchas.md)"} {
		if !strings.Contains(raw, want) {
			t.Errorf("gx-investigate/SKILL.md must name %q", want)
		}
	}
}

// TestInvestigateHasNoHerdrNames pins the investigator guide to PTY-hosted
// agents: these structural names belong to a runner that no longer exists.
func TestInvestigateHasNoHerdrNames(t *testing.T) {
	for _, file := range []string{"gx-investigate/SKILL.md", "gx-investigate/gotchas.md"} {
		raw := strings.ToLower(readFile(t, file))
		for _, banned := range []string{"herdr", "tabcreate", "agent_pane_busy"} {
			if strings.Contains(raw, banned) {
				t.Errorf("%s must not name %q", file, banned)
			}
		}
	}
}

// TestFollowUpAddHasOneRoute pins gx-follow-up as the only skill that files a
// follow-up: any other caller naming the verb would skip its dedupe.
func TestFollowUpAddHasOneRoute(t *testing.T) {
	allowed := map[string]bool{"gx-local-tracker.md": true, "gx-tracker-follow-ups.md": true, "gx-follow-up/SKILL.md": true}
	for _, rel := range bundleMarkdownFiles(t) {
		if !allowed[rel] && strings.Contains(readFile(t, rel), "follow-up add") {
			t.Errorf("%s names `follow-up add`; file follow-ups through the gx-follow-up skill", rel)
		}
	}
}

// TestInvestigateHasNoNudgeGrant pins that gx-investigate never nudges a pane
// itself: the daemon's nudge verb owns that now, so a mention may only forbid it.
func TestInvestigateHasNoNudgeGrant(t *testing.T) {
	for line := range strings.SplitSeq(readFile(t, "gx-investigate/SKILL.md"), "\n") {
		if strings.Contains(strings.ToLower(line), "nudge") && !strings.HasPrefix(line, "- never:") {
			t.Errorf("gx-investigate/SKILL.md grants a nudge: %q", line)
		}
	}
}

// representativeTicket exercises the exact shape gx-to-tickets/SKILL.md's
// <ticket-template> produces, including an explicit "none" seam with
// rationale (the acceptance criterion for tickets that need no automated
// seam) — checked against gx's real ticket validator, not a hand-rolled
// parser, so this test fails if the template and the validator ever
// disagree about what a valid ticket looks like.
const representativeTicket = `---
id: "01"
status: open
blocked_by: []
split: []
type: implement
expected_context_window: 20000
---
# 01 — Example ticket

## What to build

The end-to-end behaviour this ticket makes work.

## Test seams

none — this ticket only adds documentation, no automated behavior to observe.

## Acceptance criteria

- [ ] Acceptance criterion 1
`

func TestRepresentativeTicketValidates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "01-example.md")
	if err := os.WriteFile(path, []byte(representativeTicket), 0o644); err != nil {
		t.Fatalf("writing representative ticket: %v", err)
	}
	if _, err := schema.ParseTicket(path); err != nil {
		t.Errorf("representative ticket failed gx's validator: %v", err)
	}
}
