package mockresults

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/testutil"
)

const testMockHTML = `<section data-mock-state="down" data-mock-width="390">
  <b data-mock-part="pill"></b><i data-mock-part="strip"></i>
</section>
<section data-mock-state="up" data-mock-width="390"><b data-mock-part="pill"></b></section>`

// fixture is a project with one ticket, a worktree repo and a mock file.
type fixture struct {
	repo, project, ticket, mock string
}

// newFixture builds a repo with webui/src, a fresh webui/dist and a fixture
// dir, all committed (dist ignored), and a project whose ticket 02 has the given
// "## Mock check" lines ({mock} is the mock path).
func newFixture(t *testing.T, check string) fixture {
	t.Helper()
	f := fixture{repo: testutil.TempRepo(t)}
	testutil.WriteFile(t, f.repo, "webui/src/a.ts", "a")
	testutil.WriteFile(t, f.repo, "notes.txt", "n")
	testutil.WriteFile(t, f.repo, "testutil/gxfixture/f.go", "package gxfixture")
	testutil.WriteFile(t, f.repo, ".gitignore", "webui/dist/\n")
	testutil.GitOutput(t, f.repo, "add", ".")
	testutil.GitOutput(t, f.repo, "commit", "-m", "web")
	freshBuild(t, f.repo)

	f.project = t.TempDir()
	testutil.WriteFile(t, f.project, "project.json", fmt.Sprintf(`{"repo": %q}`, f.repo))
	f.mock = filepath.Join(f.project, "demo", "mocks", "01.html")
	testutil.WriteFile(t, f.project, "demo/mocks/01.html", testMockHTML)
	body := "# T\n\n## Mock check\n\n" + strings.ReplaceAll(check, "{mock}", f.mock) + "\n\n## Other\n\nkeep\n"
	testutil.WriteFile(t, f.project, "demo/issues/02-t.md",
		"---\nid: \"02\"\nstatus: claimed\ntype: implement\n---\n\n"+body)
	f.ticket = filepath.Join(f.project, "demo", "issues", "02-t.md")
	return f
}

// freshBuild writes a dist index.html newer than every file under webui/src.
func freshBuild(t *testing.T, repo string) {
	t.Helper()
	testutil.WriteFile(t, repo, "webui/dist/index.html", "<html>")
	later := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(repo, "webui/dist/index.html"), later, later); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) options(verdict string, pngs ...string) AddOptions {
	return AddOptions{
		TicketPath: f.ticket, WorktreeDir: f.repo, ProjectDir: f.project,
		Mock: f.mock, State: "down", Width: "390", Part: "pill", Verdict: verdict, PNGs: pngs,
	}
}

func (f fixture) body(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(f.ticket)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func writeTestPNG(t *testing.T, side int) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "shot.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	img := image.NewRGBA(image.Rect(0, 0, side, side))
	for i := range img.Pix {
		img.Pix[i] = byte(i * 7 % 251)
	}
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
	return path
}

const perStateCheck = "- {mock}, down, 390px, parts: pill, strip\n- {mock}, up, 390px, parts: pill"
