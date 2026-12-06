package scripts_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// runWebTypesCheck runs the script in a temp repo whose `make` is a stub: the
// stub runs makeBody inside the repo root.
func runWebTypesCheck(t *testing.T, makeBody string) (out string, code int, gen string) {
	t.Helper()
	src, err := os.ReadFile("webtypes-check.sh")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	gen = filepath.Join(root, "webui", "src", "generated")
	if err := os.MkdirAll(gen, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gen, "server.ts"), []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(root, "scripts", "webtypes-check.sh")
	if err := os.WriteFile(script, src, 0o755); err != nil {
		t.Fatal(err)
	}
	stubs := t.TempDir()
	stub := "#!/usr/bin/env bash\n" + makeBody + "\n"
	if err := os.WriteFile(filepath.Join(stubs, "make"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", script)
	cmd.Env = append(os.Environ(), "PATH="+stubs+string(os.PathListSeparator)+os.Getenv("PATH"))
	b, err := cmd.CombinedOutput()
	if exitErr, ok := err.(*exec.ExitError); ok {
		return string(b), exitErr.ExitCode(), gen
	}
	if err != nil {
		t.Fatalf("webtypes-check.sh: %v\n%s", err, b)
	}
	return string(b), 0, gen
}

func TestWebTypesCheck(t *testing.T) {
	t.Run("unchanged", func(t *testing.T) {
		out, code, _ := runWebTypesCheck(t, `printf 'old\n' > webui/src/generated/server.ts`)
		if code != 0 {
			t.Fatalf("exit %d, want 0:\n%s", code, out)
		}
	})
	t.Run("changed", func(t *testing.T) {
		out, code, gen := runWebTypesCheck(t, `printf 'new\n' > webui/src/generated/server.ts`)
		if code == 0 {
			t.Fatalf("exit 0, want non-zero:\n%s", out)
		}
		for _, want := range []string{"webui/src/generated/server.ts", "make web-types has rewritten", "rerun gx check"} {
			if !strings.Contains(out, want) {
				t.Errorf("output lacks %q:\n%s", want, out)
			}
		}
		got, err := os.ReadFile(filepath.Join(gen, "server.ts"))
		if err != nil || string(got) != "new\n" {
			t.Errorf("regenerated file = %q, %v; want it left in place", got, err)
		}
	})
	t.Run("added", func(t *testing.T) {
		out, code, _ := runWebTypesCheck(t, `printf 'x\n' > webui/src/generated/extra.ts`)
		if code == 0 {
			t.Fatalf("exit 0, want non-zero:\n%s", out)
		}
		if !strings.Contains(out, "webui/src/generated/extra.ts") {
			t.Errorf("output does not name the new file:\n%s", out)
		}
	})
	t.Run("generator fails", func(t *testing.T) {
		out, code, _ := runWebTypesCheck(t, `echo 'tygo exploded'; exit 3`)
		if code == 0 {
			t.Fatalf("exit 0, want non-zero:\n%s", out)
		}
		if !strings.Contains(out, "tygo exploded") {
			t.Errorf("output lacks the generator's output:\n%s", out)
		}
	})
}
