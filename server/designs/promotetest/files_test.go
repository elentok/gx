package promotetest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/server"
	"github.com/elentok/gx/server/chatdrafts"
	"github.com/elentok/gx/server/servertest"
	"github.com/elentok/gx/tickets/epicwrite"
	"github.com/elentok/gx/tickets/promotecopy"
)

// startWithFile is a promoteFixture whose Design holds notes.txt, in a ticket
// store that is a git repo. path is the file relative to the Design's folder.
func startWithFile(t *testing.T, opts ...func(*server.Config)) (f promoteFixture, path string) {
	t.Helper()
	src := filepath.Join(t.TempDir(), "notes.txt")
	writeFile(t, src, "hello")
	f = startPromoteWith(t, "idea", []string{src}, opts...)
	servertest.GitOut(t, filepath.Dir(f.project), "init")
	held, err := filepath.Glob(filepath.Join(f.mapDir, ".attached-files", "*", "notes.txt"))
	if err != nil || len(held) != 1 {
		t.Fatalf("Design files = %v, %v", held, err)
	}
	path, err = filepath.Rel(f.mapDir, held[0])
	if err != nil {
		t.Fatal(err)
	}
	return f, path
}

func (f promoteFixture) assertOutOfGit(t *testing.T) {
	t.Helper()
	listed := servertest.GitOut(t, filepath.Dir(f.project), "status", "--porcelain", "--untracked-files=all")
	if strings.Contains(listed, "notes.txt") {
		t.Errorf("git lists the file:\n%s", listed)
	}
}

func TestPromoteCarriesTheFiles(t *testing.T) {
	f, path := startWithFile(t)
	// Promote writes the line itself, whatever happened to the Start's.
	if err := os.Remove(filepath.Join(filepath.Dir(f.project), ".gitignore")); err != nil {
		t.Fatal(err)
	}

	res, err := f.promote(t, "proj:idea", "what we found")
	if err != nil || res.Refused || !res.EpicCreated {
		t.Fatalf("promote = %+v, %v, want a created epic", res, err)
	}

	f.assertFile(t, filepath.Join(f.mapDir, path), "hello")
	f.assertOutOfGit(t)
}

func TestRetriedPromoteCarriesTheFiles(t *testing.T) {
	hooks := t.TempDir()
	disarm := armHook(t, hooks, chatdrafts.HookPromoteCreateFail)
	f, path := startWithFile(t, func(c *server.Config) { c.ForkHookDir = hooks })
	f.promoteUnfinished(t, "proj:idea")
	// The saved copy is the only holder now.
	f.assertFile(t, filepath.Join(promotecopy.Dir(f.project, "idea"), path), "hello")
	f.assertOutOfGit(t)
	disarm()

	res, err := retryRig{promoteFixture: f}.retry(t)
	if err != nil || res.Refused || !res.EpicCreated {
		t.Fatalf("retry = %+v, %v, want a created epic", res, err)
	}

	f.assertFile(t, filepath.Join(f.mapDir, path), "hello")
	f.assertOutOfGit(t)
}

func TestStartRestoresTheFilesOfACreatedInitiative(t *testing.T) {
	f := startPromote(t)
	src := filepath.Join(t.TempDir(), "notes.txt")
	writeFile(t, src, "hello")
	c := promotecopy.Copy{Name: "idea", Body: "the idea\n", Findings: "what we found", Unfinished: true,
		Files: []epicwrite.AttachedFile{{ID: "aaaa", Src: src}}}
	if err := promotecopy.Save(f.project, c, nil); err != nil {
		t.Fatal(err)
	}
	// As cut between the create and the copy of the files.
	writeFile(t, filepath.Join(f.mapDir, "ticket.md"), "---\nkind: initiative\nstatus: open\n---\n\n# idea\n")

	f.restart(t)
	f.awaitCopyGone(t)

	f.assertFile(t, filepath.Join(f.mapDir, ".attached-files", "aaaa", "notes.txt"), "hello")
}
