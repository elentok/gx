package check

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

// affectedModule is a small module: leaf <- mid <- top, other alone, helper
// imported only by usesit's test, emb embedding data.txt, tu a testutil
// package used by user, and tagged behind a build tag.
var affectedModule = map[string]string{
	"go.mod":                "module example.com/m\n\ngo 1.21\n",
	"leaf/leaf.go":          "package leaf\n\nfunc L() int { return 1 }\n",
	"mid/mid.go":            "package mid\n\nimport \"example.com/m/leaf\"\n\nfunc M() int { return leaf.L() }\n",
	"top/top.go":            "package top\n\nimport \"example.com/m/mid\"\n\nfunc T() int { return mid.M() }\n",
	"other/other.go":        "package other\n\nfunc O() int { return 1 }\n",
	"helper/helper.go":      "package helper\n\nfunc H() int { return 1 }\n",
	"usesit/usesit.go":      "package usesit\n",
	"usesit/usesit_test.go": "package usesit\n\nimport (\n\t\"testing\"\n\n\t\"example.com/m/helper\"\n)\n\nfunc TestH(t *testing.T) { _ = helper.H() }\n",
	"emb/emb.go":            "package emb\n\nimport _ \"embed\"\n\n//go:embed data.txt\nvar Data string\n",
	"emb/data.txt":          "one\n",
	"testutil/tu/tu.go":     "package tu\n\nfunc U() int { return 1 }\n",
	"user/user.go":          "package user\n\nimport \"example.com/m/testutil/tu\"\n\nfunc X() int { return tu.U() }\n",
	"tagged/tagged.go":      "//go:build special\n\npackage tagged\n\nfunc G() int { return 1 }\n",
	"bin/bin.go":            "package bin\n",
	"bin/bin_test.go":       "package bin\n\nimport \"testing\"\n\nfunc TestBuildsBinary(t *testing.T) {}\n\nfunc TestOther(t *testing.T) {}\n",
}

// affectedLine commits affectedModule and then change, and returns the
// `affected:` line of an affected run since the first commit.
func affectedLine(t *testing.T, checks string, change map[string]string) string {
	t.Helper()
	repo := repoWithChecks(t, checks)
	for name, body := range affectedModule {
		testutil.WriteFile(t, repo, name, body)
	}
	testutil.CommitAll(t, repo, "module")
	for name, body := range change {
		testutil.WriteFile(t, repo, name, body)
	}
	testutil.CommitAll(t, repo, "change")
	res, err := Run(Options{Dir: repo, DataDir: t.TempDir(), Kinds: []string{"test"}, Mode: ModeSince, Since: "HEAD~1", Affected: true, Env: os.Environ()})
	if err != nil {
		t.Fatal(err)
	}
	// A change that picks no package runs nothing, which is ExitNone.
	if res.Exit != ExitPass && res.Exit != ExitNone {
		data, _ := os.ReadFile(filepath.Join(filepath.Dir(res.Summary), "test.log"))
		t.Fatalf("exit %d\n%s", res.Exit, data)
	}
	return res.Affected
}

const affectedChecks = `{"test":{"full":"true","binary-tests":["./bin:^TestBuildsBinary$"]}}`

func TestAffectedLeafChangePicksLeafAndImporters(t *testing.T) {
	got := affectedLine(t, `{"test":{"full":"true"}}`, map[string]string{"leaf/leaf.go": "package leaf\n\nfunc L() int { return 2 }\n"})
	if want := "affected: picked ./leaf ./mid ./top"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAffectedFileOnlyATestImportsPicksTheImportingPackage(t *testing.T) {
	got := affectedLine(t, `{"test":{"full":"true"}}`, map[string]string{"helper/helper.go": "package helper\n\nfunc H() int { return 2 }\n"})
	if want := "affected: picked ./helper ./usesit"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAffectedEmbeddedFilePicksTheEmbeddingPackage(t *testing.T) {
	got := affectedLine(t, `{"test":{"full":"true"}}`, map[string]string{"emb/data.txt": "two\n"})
	if want := "affected: picked ./emb"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAffectedTestOnlyChangeRunsThatPackageAlone(t *testing.T) {
	got := affectedLine(t, `{"test":{"full":"true"}}`, map[string]string{"usesit/usesit_test.go": affectedModule["usesit/usesit_test.go"] + "\n// edit\n"})
	if want := "affected: picked ./usesit"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestAffectedTestutilChangePicksItsImportersWithoutFallback(t *testing.T) {
	got := affectedLine(t, `{"test":{"full":"true"}}`, map[string]string{"testutil/tu/tu.go": "package tu\n\nfunc U() int { return 2 }\n"})
	if want := "affected: picked ./testutil/tu ./user"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if strings.Contains(got, "fell back") {
		t.Errorf("fell back: %q", got)
	}
}

// Large: binary tests could be skipped on a Go file change, which needs the real go list and git diff together.
func TestAffectedBinaryTestsRunOnAnyGoFileChange(t *testing.T) {
	change := map[string]string{"other/other.go": "package other\n\nfunc O() int { return 2 }\n"}
	if got := affectedLine(t, affectedChecks, change); got != "affected: picked ./other [-run ^TestBuildsBinary$ ./bin]" {
		t.Errorf("with the list: %q", got)
	}
	if got := affectedLine(t, `{"test":{"full":"true"}}`, change); got != "affected: picked ./other" {
		t.Errorf("without the list: %q", got)
	}
	// A change to a non-Go file adds none.
	if got := affectedLine(t, affectedChecks, map[string]string{"emb/data.txt": "two\n"}); got != "affected: picked ./emb" {
		t.Errorf("non-Go change: %q", got)
	}
}

func TestAffectedBuildTagDecidesWhetherAFileIsInTheGraph(t *testing.T) {
	change := map[string]string{"tagged/tagged.go": "//go:build special\n\npackage tagged\n\nfunc G() int { return 2 }\n"}
	if got := affectedLine(t, `{"test":{"full":"true","go-tags":["special"]}}`, change); got != "affected: picked ./tagged" {
		t.Errorf("with the tag: %q", got)
	}
	if got := affectedLine(t, `{"test":{"full":"true"}}`, change); strings.Contains(got, "tagged") {
		t.Errorf("without the tag: %q", got)
	}
}

// logAtWrite records the size of the test log when each line is written.
type logAtWrite struct {
	dataDir string
	lines   []string
	sizes   []int64
}

func (w *logAtWrite) Write(p []byte) (int, error) {
	w.lines = append(w.lines, strings.TrimSpace(string(p)))
	size := int64(-1)
	logs, _ := filepath.Glob(filepath.Join(w.dataDir, "check", "*", "test.log"))
	if len(logs) == 1 {
		if fi, err := os.Stat(logs[0]); err == nil {
			size = fi.Size()
		}
	}
	w.sizes = append(w.sizes, size)
	return len(p), nil
}

func TestAffectedPickReachesProgressBeforeTestsRun(t *testing.T) {
	repo := repoWithChecks(t, `{"test":{"full":"true"}}`)
	for name, body := range affectedModule {
		testutil.WriteFile(t, repo, name, body)
	}
	testutil.CommitAll(t, repo, "module")
	testutil.WriteFile(t, repo, "leaf/leaf.go", "package leaf\n\nfunc L() int { return 2 }\n")
	testutil.CommitAll(t, repo, "change")
	dataDir := t.TempDir()
	w := &logAtWrite{dataDir: dataDir}
	res, err := Run(Options{Dir: repo, DataDir: dataDir, Kinds: []string{"test"}, Mode: ModeSince, Since: "HEAD~1", Affected: true, Env: os.Environ(), Progress: w})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"affected: picked ./leaf ./mid ./top"}; !slices.Equal(w.lines, want) {
		t.Fatalf("progress lines %q, want %q", w.lines, want)
	}
	if w.sizes[0] != 0 {
		t.Errorf("test log held %d bytes when the pick was printed, want 0", w.sizes[0])
	}
	if res.Affected != w.lines[0] {
		t.Errorf("summary line %q differs from progress %q", res.Affected, w.lines[0])
	}
}

func TestAffectedPlainSinceStaysFilesOnly(t *testing.T) {
	repo := repoWithChecks(t, `{"test":{"full":"true"}}`)
	for name, body := range affectedModule {
		testutil.WriteFile(t, repo, name, body)
	}
	testutil.CommitAll(t, repo, "module")
	testutil.WriteFile(t, repo, "leaf/leaf.go", "package leaf\n\nfunc L() int { return 2 }\n")
	testutil.CommitAll(t, repo, "change")
	res, err := Run(Options{Dir: repo, DataDir: t.TempDir(), Kinds: []string{"test"}, Mode: ModeSince, Since: "HEAD~1", Env: os.Environ()})
	if err != nil {
		t.Fatal(err)
	}
	log, err := os.ReadFile(res.Kinds[0].Log)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(log), "./leaf") || strings.Contains(string(log), "./mid") {
		t.Errorf("a --since run must test only the changed package:\n%s", log)
	}
}

// affectedWebRun commits a web package with a fake vitest (which records its
// argv), changes a.test.ts, and runs the test kind under --affected.
func affectedWebRun(t *testing.T, checks string) (Result, string) {
	t.Helper()
	repo := repoWithChecks(t, checks)
	web := filepath.Join(repo, "webui")
	bin := filepath.Join(web, "node_modules", ".bin")
	testutil.Mkdir(t, bin)
	testutil.WriteFile(t, web, "package.json", `{"devDependencies":{"vitest":"1"}}`)
	testutil.WriteFile(t, web, "pnpm-lock.yaml", "")
	testutil.WriteFile(t, repo, ".gitignore", "node_modules\n")
	argv := filepath.Join(t.TempDir(), "argv.txt")
	testutil.WriteFile(t, bin, "vitest", "#!/bin/sh\necho \"$@\" > "+argv+"\nexit 0\n")
	if err := os.Chmod(filepath.Join(bin, "vitest"), 0o755); err != nil {
		t.Fatal(err)
	}
	testutil.WriteFile(t, web, "a.test.ts", "")
	testutil.CommitAll(t, repo, "web package")
	testutil.WriteFile(t, web, "a.test.ts", "// edit\n")
	testutil.CommitAll(t, repo, "change")
	pm := t.TempDir()
	testutil.WriteFile(t, pm, "pnpm", "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(pm, "pnpm"), 0o755); err != nil {
		t.Fatal(err)
	}
	res, err := Run(Options{Dir: repo, DataDir: t.TempDir(), Kinds: []string{"test"}, Mode: ModeSince, Since: "HEAD~1", Affected: true, Env: []string{"PATH=" + pm + string(os.PathListSeparator) + os.Getenv("PATH")}})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(argv)
	return res, string(data)
}

func TestAffectedWebRunsVitestRelatedAndPrintsTheFiles(t *testing.T) {
	res, argv := affectedWebRun(t, `{"test":{"full":"true"}}`)
	if want := "affected: picked webui/a.test.ts"; res.Affected != want {
		t.Errorf("got %q, want %q", res.Affected, want)
	}
	if !strings.HasPrefix(argv, "related ") || !strings.HasSuffix(strings.TrimSpace(argv), " a.test.ts") {
		t.Errorf("vitest argv %q is not `related ... a.test.ts`", argv)
	}
}

func TestAffectedWebCustomChangedWithoutAffectedFallsBackToFull(t *testing.T) {
	res, _ := affectedWebRun(t, `{"test":{"full":"true","changed":"true"}}`)
	if want := "affected: fell back to the full test command (custom changed command and no affected command)"; res.Affected != want {
		t.Errorf("got %q, want %q", res.Affected, want)
	}
}
