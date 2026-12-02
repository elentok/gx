// Package fakebin builds and installs the binaries a fixture runs.
package fakebin

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Build returns given when set, and otherwise builds pkg into out.
func Build(given, out, pkg string) (string, error) {
	if given != "" {
		return filepath.Abs(given)
	}
	// The gxfixture tag adds the fake NoChat harness to the gx binary.
	if b, err := exec.Command("go", "build", "-tags", "gxfixture", "-o", out, pkg).CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build %s: %w\n%s", pkg, err, b)
	}
	return out, nil
}

// Install is Build followed by a symlink to the binary as binDir/name.
func Install(binDir, name, given, out, pkg string) error {
	bin, err := Build(given, out, pkg)
	if err != nil {
		return err
	}
	return os.Symlink(bin, filepath.Join(binDir, name))
}
