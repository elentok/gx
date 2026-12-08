package ticketsdraft

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

const testNamesPlan = `tickets:
  - slug: alpha
    title: Alpha thing
    window: 40000
    entry_symbols: [runAlpha]
    test_files: ["cmd/names_test.go:TestOne", webui/src/a.test.ts, webui/src/b.test.tsx, webui/e2e/names.e2e.ts, cmd/absent_test.go]
`

var testNamesFiles = map[string]string{
	"webui/package.json": "{}\n",
	"cmd/names_test.go": `package cmd

import "testing"

type fakeClock struct{ now int }

func (c *fakeClock) tick(n int) int { return c.now + n }

func TestMain(m *testing.M) {}

func TestOne(t *testing.T) {}

func FuzzTwo(f *testing.F) {}

func BenchmarkThree(b *testing.B) {}

func ExampleFour() {}

func Testify() {}

func newClock(
	t *testing.T,
	start int,
) (*fakeClock, error) {
	return nil, nil
}
`,
	"webui/src/a.test.ts": `import { it } from 'vitest'

// it('commented out', () => {})
function makeRow(id: number): Row {
  return { id }
}

describe("the user's rows", () => {
  it.each([1, 2])('row %i renders', () => {})
  it.skip(` + "`keeps \"both\" quotes`" + `, () => {
    const inner = () => 1
  })
})
`,
	"webui/src/b.test.tsx": `const renderPane = async (props: Props = {}) => {
  render(<Pane {...props} />)
}

export class FakeSocket {}

const LIMIT = 3

it.each` + "`\n  a    | b\n  ${1} | ${2}\n`" + `('adds $a', () => {})
test.only("says \"hi\"", () => {
  const url = '/x'.split('/')
})
`,
	"webui/e2e/names.e2e.ts": `const openQueue = async (page: Page) => {
  await page.goto('/queue')
}

const line = ` + "`${JSON.stringify({\n  // the child's start\n  n: 1,\n})}`" + `

test.describe('queue page', () => {
  test('1. Shows the queue', async ({ page }) => {})
})
`,
}

func TestTicketsDraft_PrintsTestNamesAndHelpers(t *testing.T) {
	d, plan, manifest := draftSetup(t, testNamesPlan)
	writeRepoFiles(t, d, testNamesFiles)
	// The claim lint already reports the absent file, so draft exits non-zero.
	out, _ := draftOut(t, d, plan, manifest)
	if strings.Count(out, "miss: ") != 1 || !strings.Contains(out, "miss: alpha: cmd/absent_test.go: no such file") {
		t.Fatalf("misses beyond the absent file:\n%s", out)
	}
	body := readFile(t, filepath.Join(filepath.Dir(manifest), "draft-body-alpha.md"))

	for _, want := range []string{
		"- tests and helpers of `cmd/names_test.go`:\n  ```\n" +
			"  helper type fakeClock struct{ now int }\n" +
			"  helper func (c *fakeClock) tick(n int) int\n" +
			"  helper func TestMain(m *testing.M)\n" +
			"  test TestOne\n" +
			"  test FuzzTwo\n" +
			"  test BenchmarkThree\n" +
			"  test ExampleFour\n" +
			"  helper func Testify()\n" +
			"  helper func newClock(t *testing.T, start int) (*fakeClock, error)\n" +
			"  ```\n",
		"- tests and helpers of `webui/src/a.test.ts`:\n  ```\n" +
			"  helper function makeRow(id: number): Row\n" +
			"  test the user's rows\n" +
			"  test row %i renders\n" +
			"  test keeps \"both\" quotes\n" +
			"  ```\n",
		"- tests and helpers of `webui/src/b.test.tsx`:\n  ```\n" +
			"  helper const renderPane = async (props: Props = {}) =>\n" +
			"  helper export class FakeSocket {}\n" +
			"  test adds $a\n" +
			"  test says \\\"hi\\\"\n" +
			"  ```\n",
		"- tests and helpers of `webui/e2e/names.e2e.ts`:\n  ```\n" +
			"  helper const openQueue = async (page: Page) =>\n" +
			"  test queue page\n" +
			"  test 1. Shows the queue\n" +
			"  ```\n",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "of `cmd/absent_test.go`") {
		t.Errorf("a missing file added facts:\n%s", body)
	}
}

func TestTicketsDraft_QuotedTestTitlesAreNotClaims(t *testing.T) {
	d, plan, manifest := draftSetup(t, strings.Replace(submitPlan,
		"[cmd/alpha_test.go]", "[cmd/alpha_test.go, webui/src/q.test.ts]", 1))
	d.CommandTree = func() *cobra.Command { return &cobra.Command{Use: "gx"} }
	writeRepoFiles(t, d, map[string]string{
		"webui/package.json":  "{}\n",
		"cmd/alpha_test.go":   "package cmd\n\nfunc helper(s string) {}\n",
		"cmd/beta_test.go":    "package cmd\n",
		"webui/src/q.test.ts": "it('runs `npx vitest` on `docs/nowhere.md` {{nope}}', () => {})\n",
	})

	out := mustDraft(t, d, plan, manifest)
	if strings.Contains(out, "miss:") {
		t.Errorf("draft reported a miss:\n%s", out)
	}
	body := readFile(t, filepath.Join(filepath.Dir(manifest), "draft-body-alpha.md"))
	if !strings.Contains(body, "  test runs `npx vitest` on `docs/nowhere.md`") {
		t.Fatalf("body lacks the quoting title:\n%s", body)
	}
	if strings.Contains(body, "of `cmd/beta_test.go`") {
		t.Errorf("another ticket's file leaked in:\n%s", body)
	}
	fillBody(t, manifest, "alpha")
	out, errOut, err := submitOut(t, d, manifest, "alpha")
	if err != nil || !strings.Contains(out, "written") {
		t.Fatalf("submit: %v\n%s%s", err, out, errOut)
	}
}
