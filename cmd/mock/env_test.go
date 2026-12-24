package mock

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/elentok/gx/cmd/cmdbase"
	"github.com/elentok/gx/cmd/cmdtest"
	"github.com/elentok/gx/config"
)

func TestShot_PlaywrightFromAgentsEnvPath(t *testing.T) {
	dir, tools := t.TempDir(), t.TempDir()
	script := "#!/bin/sh\nprintf '%s' '{\"isError\":false,\"result\":\"{\\\"hidden\\\":[]}\"}'\n"
	if err := os.WriteFile(filepath.Join(tools, "playwright-cli"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "m.html"), []byte(handSection), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	env := cmdbase.Env{
		Stdout: &out, Stderr: &out,
		Getwd: func() (string, error) { return dir, nil },
		Env:   []string{"PATH=/nonexistent"},
		LoadConfig: func() (config.Config, error) {
			var cfg config.Config
			cfg.Agents.Env = []string{"PATH=" + tools}
			return cfg, nil
		},
	}
	if err := cmdtest.Run(t, env, []string{"mock", "shot", "m.html", "--out", "shots"}, New(Deps{Env: env})); err != nil {
		t.Fatalf("mock shot: %v\n%s", err, out.String())
	}
}
