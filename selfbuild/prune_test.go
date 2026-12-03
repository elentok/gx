package selfbuild_test

import (
	"bufio"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/selfbuild"
)

// built resolves a new checkout into state and returns its binary.
func built(t *testing.T, state string) (sub, bin string) {
	t.Helper()
	_, sub = checkout(t, selfbuild.Module)
	bin, notice := resolve(sub, "/usr/bin/gx", state, writeBuild)
	if bin == "" || notice != "" {
		t.Fatalf("bin = %q, notice = %q, want a build", bin, notice)
	}
	return sub, bin
}

// age makes bin's entry look unused for d.
func age(t *testing.T, bin string, d time.Duration) {
	t.Helper()
	then := time.Now().Add(-d)
	if err := os.Chtimes(filepath.Dir(bin), then, then); err != nil {
		t.Fatal(err)
	}
}

func assertExists(t *testing.T, path string, want bool) {
	t.Helper()
	_, err := os.Stat(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if got := err == nil; got != want {
		t.Errorf("%s exists = %t, want %t", path, got, want)
	}
}

func TestResolve_ABuildPrunesTheEntriesUnusedTooLong(t *testing.T) {
	state := t.TempDir()
	_, stale := built(t, state)
	_, recent := built(t, state)
	age(t, stale, 7*time.Hour)
	age(t, recent, 5*time.Hour)
	// Not an entry of selfbuild's, so not its to remove.
	foreign := filepath.Join(filepath.Dir(filepath.Dir(stale)), "keep-me", "gx")
	if err := os.MkdirAll(foreign, 0o755); err != nil {
		t.Fatal(err)
	}
	age(t, foreign, 7*time.Hour)

	built(t, state)

	assertExists(t, filepath.Dir(stale), false)
	assertExists(t, recent, true)
	assertExists(t, foreign, true)
}

func TestResolve_AReusedEntryCountsAsUsed(t *testing.T) {
	state := t.TempDir()
	sub, bin := built(t, state)
	age(t, bin, 7*time.Hour)

	// go build may leave an up-to-date binary untouched.
	resolve(sub, "/usr/bin/gx", state, func(string, string) error { return nil })
	built(t, state)

	assertExists(t, bin, true)
}

func TestResolve_KeepsTheRunningExecutablesEntry(t *testing.T) {
	state := t.TempDir()
	_, running := built(t, state)
	age(t, running, 7*time.Hour)
	_, sub := checkout(t, selfbuild.Module)

	resolve(sub, running, state, writeBuild)

	assertExists(t, running, true)
}

func TestResolve_KeepsAnEntryBeingBuilt(t *testing.T) {
	state := t.TempDir()
	_, sub := checkout(t, selfbuild.Module)
	resolve(sub, "/usr/bin/gx", state, func(r, out string) error {
		if err := writeBuild(r, out); err != nil {
			return err
		}
		// A build outlasting the age limit, while another gx builds.
		age(t, out, 7*time.Hour)
		built(t, state)
		assertExists(t, out, true)
		return nil
	})
}

func TestDelegation_KeepsTheEntryItIsRunning(t *testing.T) {
	_, sub := checkout(t, selfbuild.Module)
	state := t.TempDir()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	var bin string
	delegation := &selfbuild.Delegation{Executable: "/usr/bin/gx", Build: func(_, out string) error {
		bin = out
		return os.WriteFile(out, []byte("#!/bin/sh\necho ready\nread _\n"), 0o755)
	}}
	env := cmdtest.TempEnv(t)
	done := make(chan error, 1)
	go func() {
		_, _, err := delegation.Run(sub, state, env, selfbuild.Streams{In: inR, Out: outW, Err: io.Discard})
		outW.Close()
		done <- err
	}()
	t.Cleanup(func() {
		inW.Close()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	line, err := bufio.NewReader(outR).ReadString('\n')
	if err != nil || strings.TrimSpace(line) != "ready" {
		t.Fatalf("line = %q, %v, want ready", line, err)
	}
	age(t, bin, 7*time.Hour)

	built(t, state)

	assertExists(t, bin, true)
}

func TestResolve_APruneFailureStillBuilds(t *testing.T) {
	state := t.TempDir()
	_, stuck := built(t, state)
	age(t, stuck, 7*time.Hour)
	// A read-only dir refuses to give up its file.
	if err := os.Chmod(filepath.Dir(stuck), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(filepath.Dir(stuck), 0o700); err != nil && !os.IsNotExist(err) {
			t.Error(err)
		}
	})

	built(t, state)
}
