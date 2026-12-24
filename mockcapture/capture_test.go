package mockcapture

import (
	"strings"
	"testing"
)

func TestCaptureScript_HoldsScrollRestore(t *testing.T) {
	if !strings.Contains(captureScript, ScrollRestore) {
		t.Errorf("capture.js holds no copy of ScrollRestore:\n%s", ScrollRestore)
	}
}
