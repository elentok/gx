package mockcapture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeTool writes an executable shell script named name into dir.
func fakeTool(t *testing.T, dir, name, script string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestRunCode_PlaywrightFromEnvPath(t *testing.T) {
	tools := t.TempDir()
	fakeTool(t, tools, "playwright-cli", `printf '%s' '{"isError":false,"result":"\"ran\""}'`)
	b := Browser{Env: []string{"PATH=/nonexistent", "PATH=" + tools}, Dir: t.TempDir()}
	var got string
	if err := b.RunCode("code", &got); err != nil || got != "ran" {
		t.Fatalf("RunCode = %q, %v, want the fake's reply", got, err)
	}
}

func TestRunCode_MissingPlaywright(t *testing.T) {
	b := Browser{Env: []string{"PATH=" + t.TempDir()}, Dir: t.TempDir()}
	var got string
	err := b.RunCode("code", &got)
	if err == nil {
		t.Fatal("RunCode with no playwright-cli on PATH succeeded")
	}
	for _, want := range []string{"playwright-cli not found", "PATH row to agents.env", "gx server install"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not say %q", err, want)
		}
	}
}
