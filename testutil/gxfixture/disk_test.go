package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCleanScriptHoldRunsUntilReleased(t *testing.T) {
	t.Parallel()
	release := map[string]func(dir string) error{
		"value changes": func(dir string) error { return os.WriteFile(filepath.Join(dir, "clean"), []byte("15G\n"), 0o644) },
		"file removed":  func(dir string) error { return os.Remove(filepath.Join(dir, "clean")) },
		"dir removed":   os.RemoveAll,
	}
	for name, let := range release {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(t.TempDir(), "disk")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for file, body := range map[string]string{"clean.sh": cleanScriptBody, "clean": "hold\n", "free": "5G\n"} {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			// The script prints nothing while it holds, so the shell trace is what shows it looping.
			cmd := exec.Command("sh", "-x", cleanScript(dir))
			trace, err := cmd.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = cmd.Process.Kill() })
			looped := make(chan struct{})
			done := make(chan error, 1)
			go func() {
				sleeps := 0
				for lines := bufio.NewScanner(trace); lines.Scan(); {
					if strings.Contains(lines.Text(), "sleep") {
						if sleeps++; sleeps == 2 {
							close(looped)
						}
					}
				}
				done <- cmd.Wait()
			}()

			select {
			case <-looped:
			case err := <-done:
				t.Fatalf("script ended while clean held %q: %v", "hold", err)
			case <-time.After(10 * time.Second):
				t.Fatal("script never looped")
			}
			if free, err := os.ReadFile(filepath.Join(dir, "free")); err != nil || string(free) != "5G\n" {
				t.Fatalf("free = %q, %v, want it untouched", free, err)
			}
			if err := let(dir); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatalf("released script: %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("script still running after release")
			}
			if free, err := os.ReadFile(filepath.Join(dir, "free")); err == nil && string(free) != "5G\n" {
				t.Fatalf("free = %q after release, want it untouched", free)
			}
		})
	}
}
