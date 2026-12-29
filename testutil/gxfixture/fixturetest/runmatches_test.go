package fixturetest

import (
	"os"
	"slices"
	"testing"
)

func writeTestSources(t *testing.T, sources map[string]string) {
	t.Helper()
	t.Chdir(t.TempDir())
	for name, source := range sources {
		if err := os.WriteFile(name, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTestNames_Filters(t *testing.T) {
	writeTestSources(t, map[string]string{
		"a_test.go": `package sample
func TestMain(m *testing.M) {}
func TestWanted_B(t *testing.T) {}
func TestOther(t *testing.T) {}
func TestWanted_Helper(t *testing.T, name string) {}
func wantedHelper(t *testing.T) {}
func (s suite) TestWanted_Method(t *testing.T) {}
`,
		"b_test.go": `package sample
func TestWanted_A(t *testing.T) {}
func TestAlso(t *testing.T) {}
`,
		"c.go": `package sample
func TestWanted_NotATestFile(t *testing.T) {}
`,
	})
	got, err := TestNames("TestWanted_", "TestAlso", "TestWanted_A", "TestMain")
	if want := []string{"TestAlso", "TestWanted_A", "TestWanted_B"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("TestNames = %v, %v; want %v", got, err, want)
	}
}

func TestTestNames_ParseError(t *testing.T) {
	writeTestSources(t, map[string]string{"a_test.go": "package sample\nfunc TestBroken("})
	if got, err := TestNames("Test"); err == nil {
		t.Errorf("TestNames = %v with no error, want a parse error", got)
	}
}

func TestSharedRegistry_StartedIsNilForAViewNobodyStarted(t *testing.T) {
	var g sharedRegistry
	if v := g.started("none/"); v != nil {
		t.Errorf("started = %v, want nil", v)
	}
	if _, err := g.get("one/", func() (*Running, error) { return &Running{StateDir: t.TempDir()}, nil }); err != nil {
		t.Fatal(err)
	}
	if g.started("one/") == nil {
		t.Error("started view is nil")
	}
}

func TestRunFilterMatches(t *testing.T) {
	names := []string{"TestQuestionScenarios_OneOffQuestionIsPausedAgentAsk", "TestOther_Thing"}
	for _, tc := range []struct {
		filter string
		want   bool
	}{
		{"", true},
		{"TestQuestionScenarios", true},
		{"^TestQuestionScenarios_One.*Ask$", true},
		{"Pause[d]Agent", true},
		{"TestOther_Thing/sub", true},
		{"TestUnrelated", false},
		{"^TestQuestionScenarios_Long", false},
		{"(", true}, // not a regexp: unsure, so start
		{"/sub", true},
	} {
		if got := runFilterMatches(tc.filter, names); got != tc.want {
			t.Errorf("-run %q: got %v, want %v", tc.filter, got, tc.want)
		}
	}
}
