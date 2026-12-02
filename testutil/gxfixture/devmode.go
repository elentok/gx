package main

import (
	"os"
	"path/filepath"

	"github.com/elentok/gx/testutil/gxfixture/devbuildseed"
	"github.com/elentok/gx/testutil/gxfixture/fakebin"
	"github.com/elentok/gx/testutil/vitefake"
)

// devModeControl is the fake pnpm's starting behaviour for each shape that
// turns Dev mode on; the flow moves it afterwards by rewriting the file.
var devModeControl = map[string]vitefake.Control{
	"installing": {Install: "hold"},
	"starting":   {Vite: "hold"},
}

// setupDevMode (a function, not a method, to keep fixture small) lays out the dev-mode scenario: a Dev checkout (none for
// no-checkout), the fake pnpm first on PATH with its control file, and the
// config that points the server at them. installing is the one shape with a
// stale pair (node_modules older than pnpm-lock.yaml), so the server installs.
func setupDevMode(f *fixture, shape string) (config []string, err error) {
	dir := filepath.Join(f.root, "devmode")
	bin := filepath.Join(dir, "bin")
	if err := installFakePnpm(f, dir, bin, devModeControl[shape]); err != nil {
		return nil, err
	}
	f.env = prependPath(f.env, bin)

	if shape == "no-checkout" {
		return []string{"server.web.dev-frontend=true"}, nil
	}
	checkout := filepath.Join(dir, "checkout")
	if err := devbuildseed.WriteCheckout(checkout, shape == "installing"); err != nil {
		return nil, err
	}
	config = []string{"server.web.dev-dir=" + checkout}
	if shape != "off" {
		config = append(config, "server.web.dev-frontend=true")
	}
	return config, nil
}

// installFakePnpm builds the fake pnpm into bin, writes its starting control
// file in dir and points the server at it. The caller puts bin on PATH.
func installFakePnpm(f *fixture, dir, bin string, start vitefake.Control) error {
	if err := os.MkdirAll(bin, 0o755); err != nil {
		return err
	}
	if _, err := fakebin.Build("", filepath.Join(bin, "pnpm"), "github.com/elentok/gx/testutil/vitefake/cmd/pnpm"); err != nil {
		return err
	}
	f.devControl = filepath.Join(dir, "vitefake.json")
	if err := vitefake.WriteControl(f.devControl, start); err != nil {
		return err
	}
	f.env = append(f.env, vitefake.ControlEnv+"="+f.devControl)
	return nil
}
