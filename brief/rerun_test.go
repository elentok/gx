package brief

import (
	"regexp"
	"slices"
	"testing"
)

func TestGoTestRerunArgs_KeepsFlagsReplacesPackagesWithFailingOnes(t *testing.T) {
	t.Parallel()
	failures := []Unit{
		{Location: "ex.com/b", Name: "TestB/sub", Kind: KindTest},
		{Location: "ex.com/b", Name: "TestB2", Kind: KindTest},
	}
	args := []string{"-count", "1", "-race", "./a", "./b", "./c", "-run", "X", "-args", "-flag"}
	got := GoTest{}.RerunArgs(args, failures)
	want := []string{"-count", "1", "-race", "ex.com/b", "-run", "^(TestB|TestB2)$", "-args", "-flag"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPlaywrightRerunArgs_RunsOnlyTheFailingFilesAndTitles(t *testing.T) {
	t.Parallel()
	out := "  1) [chromium] › a.e2e.ts:12:5 › 2. Epic (wide) › open it ───\n\n    Error: boom\n\n" +
		"  2) [chromium] › b.e2e.ts:9:3 › Menu › narrow ───\n\n    Error: boom\n\n" +
		"  3) [chromium] › b.e2e.ts:20:3 › 7. Last ───\n\n    Error: boom\n\n" +
		"  3 failed\n" +
		"    [chromium] › a.e2e.ts:12:5 › 2. Epic (wide) ───\n" +
		"    [chromium] › b.e2e.ts:9:3 › Menu › narrow ───\n" +
		"    [chromium] › b.e2e.ts:20:3 › 7. Last ───\n"
	failures := Playwright{}.Parse([]byte(out), 1).Failures
	args := []string{"--headed", "c.e2e.ts:4", "69", "--workers", "2", "-x", "d.e2e.ts", "--grep=old", "-g", "older", "--all"}

	got := Playwright{}.RerunArgs(args, failures)

	if len(got) < 2 {
		t.Fatalf("got %q, want flags, files and a -g", got)
	}
	want := []string{"--headed", "--workers", "2", "-x", "a.e2e.ts", "b.e2e.ts", "-g"}
	if !slices.Equal(got[:len(got)-1], want) {
		t.Fatalf("got %q, want %q and a pattern", got, want)
	}
	re := regexp.MustCompile(got[len(got)-1])
	// The match string is the project, file, describes and title joined by
	// spaces, or by " › " in other versions.
	for _, s := range []string{
		"chromium a.e2e.ts 2. Epic (wide)",
		"chromium b.e2e.ts Menu narrow",
		"[chromium] › b.e2e.ts › Menu › narrow",
		"chromium b.e2e.ts 7. Last",
	} {
		if !re.MatchString(s) {
			t.Errorf("pattern %q must match %q", re, s)
		}
	}
	for _, s := range []string{
		"chromium a.e2e.ts 12. Epic (wide)",
		"chromium b.e2e.ts 7. Last of all",
		"chromium b.e2e.ts Side Menu narrow",
	} {
		if re.MatchString(s) {
			t.Errorf("pattern %q must not match %q", re, s)
		}
	}
}

func TestVitestRerunArgs_RelatedBecomesFailingFiles(t *testing.T) {
	t.Parallel()
	failures := []Unit{
		{Location: "src/page.test.ts", Name: "a b", Kind: KindTest},
		{Location: "src/page.test.ts", Name: "c", Kind: KindTest},
	}
	got := Vitest{}.RerunArgs([]string{"related", "src/connection.ts", "-t", "old"}, failures)
	want := []string{"src/page.test.ts", "-t", "^(a b|c)$"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
