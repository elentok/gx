package check

import (
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

func TestCheck_GuardSummaryListsEveryFailingTestAndViolation(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("builds the gx binary")
	}
	repo, _ := slowTestRepo(t, `{"guards":{"full":"true","changed":"gx brief go-test ./...","always":["echo plain guard broke; exit 1"]}}`)
	long := strings.Repeat("x", 400)
	testutil.WriteFile(t, repo, "a_test.go", `package tiny

import "testing"

func TestGuard(t *testing.T) {
	t.Error("first violation `+long+` end\n  Largest contributors:\n    12  big.go")
	t.Error("second violation")
	t.Log("trailing log")
}
`)
	out, code := runCheckCmd(t, repo, "--kind", "guards")
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	for _, want := range []string{
		"  example.com/tiny.TestGuard\n",
		"a_test.go:6: first violation " + long + " end\n",
		"a_test.go:7: second violation\n",
		"  plain guard broke\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("summary lacks %q:\n%s", want, out)
		}
	}
	for _, breakdown := range []string{"Largest contributors", "big.go"} {
		if strings.Contains(out, breakdown) {
			t.Errorf("summary holds the breakdown %q:\n%s", breakdown, out)
		}
	}
}
