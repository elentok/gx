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
	if strings.Contains(out, "edge.bin") || strings.Contains(out, "untracked.bin") {
		t.Errorf("flagged a file at the limit or not staged:\n%s", out)
	}
	if log := logOf(t, out, "filesize"); !strings.Contains(log, "big.bin") {
		t.Errorf("log = %q", log)
	}

	if out, code := runCheckCmd(t, repo, "--kind", "lint"); code != 0 {
		t.Errorf("--kind lint exit = %d, want 0\n%s", code, out)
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
