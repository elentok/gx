package check

import (
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

func TestCheck_LargeStagedFileFailsTheRun(t *testing.T) {
	repo := checkRepo(t, `{"lint":"true"}`)
	testutil.WriteFile(t, repo, "big.bin", strings.Repeat("x", 1_000_001))
	testutil.WriteFile(t, repo, "edge.bin", strings.Repeat("x", 1_000_000))
	testutil.WriteFile(t, repo, "untracked.bin", strings.Repeat("x", 1_000_001))
	gitOut(t, repo, "add", "big.bin", "edge.bin")
	// The staged blob is what gets committed, not the worktree file.
	testutil.WriteFile(t, repo, "big.bin", "shrunk")

	out, code := runCheckCmd(t, repo)

	if code != 1 || !strings.Contains(out, "fail  filesize") || !strings.Contains(out, "big.bin is 1000001 bytes") {
		t.Fatalf("exit = %d, want 1 naming big.bin\n%s", code, out)
	}
	if strings.Contains(out, "edge.bin") {
		t.Errorf("flagged a file at the limit:\n%s", out)
	}
	if log := logOf(t, out, "filesize"); !strings.Contains(log, "big.bin") {
		t.Errorf("log = %q", log)
	}

	if out, code := runCheckCmd(t, repo, "--kind", "lint"); code != 0 {
		t.Errorf("--kind lint exit = %d, want 0\n%s", code, out)
	}
}

func TestCheck_LargeWorktreeFilesFailADefaultRun(t *testing.T) {
	repo := checkRepo(t, `{"lint":"true","large-files":{"max-bytes":100}}`)
	big := strings.Repeat("x", 101)
	testutil.WriteFile(t, repo, ".gitignore", "ignored.bin\n")
	testutil.WriteFile(t, repo, "changed.bin", "small")
	testutil.WriteFile(t, repo, "deleted.bin", big)
	testutil.CommitAll(t, repo, "tracked")
	testutil.WriteFile(t, repo, "changed.bin", big)
	testutil.WriteFile(t, repo, "untracked.bin", big)
	testutil.WriteFile(t, repo, "ignored.bin", big)
	gitOut(t, repo, "rm", "-q", "deleted.bin")
	// Over the limit both staged and in the worktree.
	testutil.WriteFile(t, repo, "both.bin", big)
	gitOut(t, repo, "add", "both.bin")
	testutil.WriteFile(t, repo, "both.bin", big+"x")

	out, code := runCheckCmd(t, repo)

	if code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, out)
	}
	log := logOf(t, out, "filesize")
	for _, want := range []string{
		"untracked.bin is 101 bytes, over the 100 byte limit: delete it or add it to .gitignore",
		"changed.bin is 101 bytes, over the 100 byte limit: shrink or revert the change",
		"both.bin is 101 bytes, over the 100 byte limit: unstage the file",
		`add a glob to "large-files"."allow"`,
	} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
	if strings.Count(log, "both.bin") != 1 || strings.Contains(log, "ignored.bin") || strings.Contains(log, "deleted.bin") {
		t.Errorf("want both.bin once, no ignored or deleted file:\n%s", log)
	}

	gitOut(t, repo, "rm", "-qf", "--cached", "both.bin")
	testutil.WriteFile(t, repo, "both.bin", "small")
	for _, mode := range []string{"--full", "--staged"} {
		if out, code := runCheckCmd(t, repo, mode); code == 1 || strings.Contains(out, "filesize") {
			t.Errorf("%s sized a file that is not staged: exit = %d\n%s", mode, code, out)
		}
	}
}

func TestCheck_LargeCommittedFileFailsSince(t *testing.T) {
	repo := checkRepo(t, `{"lint":"true","large-files":{"max-bytes":100}}`)
	testutil.WriteFile(t, repo, "committed.bin", strings.Repeat("x", 101))
	gitOut(t, repo, "add", "committed.bin")
	// A submodule has no blob to size.
	head := strings.TrimSpace(gitOut(t, repo, "rev-parse", "HEAD"))
	gitOut(t, repo, "update-index", "--add", "--cacheinfo", "160000,"+head+",sub")
	gitOut(t, repo, "commit", "-q", "-m", "big")
	// HEAD holds the content, whatever the worktree says.
	testutil.WriteFile(t, repo, "committed.bin", "shrunk")
	testutil.WriteFile(t, repo, "untracked.bin", strings.Repeat("x", 101))

	out, code := runCheckCmd(t, repo, "--since", "HEAD~1")

	want := "committed.bin is 101 bytes, over the 100 byte limit: remove it from the commits"
	if code != 1 || !strings.Contains(out, want) {
		t.Fatalf("exit = %d, want 1 with %q\n%s", code, want, out)
	}
	if strings.Contains(out, "untracked.bin") {
		t.Errorf("--since sized an untracked file:\n%s", out)
	}
}

func TestCheck_LargeFilesConfig(t *testing.T) {
	repo := checkRepo(t, `{"lint":"true","large-files":{"max-bytes":10,"allow":["assets/**"]}}`)
	testutil.Mkdir(t, repo+"/assets")
	testutil.WriteFile(t, repo, "assets/logo.png", strings.Repeat("x", 11))
	gitOut(t, repo, "add", "assets")

	out, code := runCheckCmd(t, repo, "--staged")
	if code != 0 || strings.Contains(out, "filesize") {
		t.Fatalf("allowed file: exit = %d\n%s", code, out)
	}

	testutil.WriteFile(t, repo, "tool", strings.Repeat("x", 11))
	gitOut(t, repo, "add", "tool")
	out, code = runCheckCmd(t, repo, "--staged")
	if code != 1 || !strings.Contains(out, "tool is 11 bytes, over the 10 byte limit") {
		t.Fatalf("exit = %d, want 1 naming tool\n%s", code, out)
	}
}

func TestCheck_LargeFilesBadConfigExits2(t *testing.T) {
	for _, value := range []string{`false`, `null`, `{"max-bytes":0}`, `{"allow":[""]}`, `{"allowed":[]}`} {
		repo := checkRepo(t, `{"large-files":`+value+`}`)
		out, code := runCheckCmd(t, repo)
		if code != 2 || !strings.Contains(out, "large-files: ") {
			t.Errorf("%s: exit = %d, want 2 naming large-files\n%s", value, code, out)
		}
	}
}
