package holder

import (
	"os"
	"strings"
	"testing"
)

func TestDialogSignal_TrustDialogHasASignal(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("../../agentrunner/claudeui/testdata/trust-w160.screen.txt")
	if err != nil {
		t.Fatal(err)
	}
	if dialogSignal(strings.Split(string(b), "\n")) == "" {
		t.Error("no signal for the trust dialog")
	}
}

func TestDialogSignal_PreviewDialogDependsOnlyOnScreen(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile("../../agentrunner/claudeui/testdata/ask-preview-single.screen.txt")
	if err != nil {
		t.Fatal(err)
	}
	screen := string(b)
	rows := strings.Split(screen, "\n")

	first := dialogSignal(rows)
	if first == "" {
		t.Fatal("no dialog read from the preview screen")
	}
	if again := dialogSignal(rows); again != first {
		t.Errorf("same screen gave signals %q and %q", first, again)
	}

	// The border keeps the match off the prompt, which quotes the preview too.
	changed := strings.Replace(screen, "│ AAA-line2", "│ AAA-line9", 1)
	if changed == screen {
		t.Fatal("capture no longer holds the preview text")
	}
	if got := dialogSignal(strings.Split(changed, "\n")); got == first {
		t.Errorf("changed preview text kept signal %q", got)
	}
}
