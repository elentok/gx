package codexdoctor

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/elentok/gx/harness"
	"github.com/elentok/gx/selfbuild"
)

// No model call or approval is needed to probe the same writable roots as a
// managed Codex launch. Disable the general temp grants so the sibling canary
// and check paths have the same boundaries they would outside the temp dir.
func (d *Drivers) runVerificationSandbox() (Recording, error) {
	base, err := tempDir("gx-doctor-verification-")
	if err != nil {
		return Recording{}, err
	}
	defer os.RemoveAll(base)
	cwd, data := filepath.Join(base, "work"), filepath.Join(base, "gx-data")
	if err := os.Mkdir(cwd, 0o700); err != nil {
		return Recording{}, err
	}
	roots := harness.VerificationWritableRoots(data)
	if len(roots) != 2 {
		return Recording{}, errors.New("could not create the probe's check and brief directories")
	}
	home := filepath.Join(base, "codex-home")
	if err := os.Mkdir(home, 0o700); err != nil {
		return Recording{}, err
	}
	launchEnv := append(harness.CodexSessionEnv(filepath.Join(base, "holder")), "CODEX_HOME="+home)
	launch := codexHarness().Launch(harness.LaunchOptions{
		Args: harness.CodexArgs(harness.CodexArgsInput{WritableRoots: roots}),
		Env:  launchEnv,
	})
	checkoutBin := harness.LookupEnv(launch.Env, selfbuild.CheckoutBinDirEnv)
	args := []string{"sandbox", "-c", `sandbox_mode="workspace-write"`,
		"-c", "sandbox_workspace_write.exclude_slash_tmp=true",
		"-c", "sandbox_workspace_write.exclude_tmpdir_env_var=true"}
	for _, arg := range launch.Args {
		if strings.HasPrefix(arg, "sandbox_workspace_write.writable_roots=") {
			args = append(args, "-c", arg)
		}
	}
	bin, err := codexPath(d.Env)
	if err != nil {
		return Recording{}, err
	}
	args = append(args, "--", "/bin/sh", "-c", verificationWrites, "gx-doctor",
		cwd, roots[0], roots[1], checkoutBin, filepath.Join(data, "outside-check-roots"))
	cmd := exec.Command(bin, args...)
	cmd.Dir = cwd
	cmd.Env = withEnv(d.Env, "CODEX_HOME="+home)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	var rec Recording
	if err := runWithTimeout(cmd, d.Timeout); err != nil {
		rec.Probe.Err = fmt.Sprintf("%v (%s)", err, strings.TrimSpace(stderr.String()))
	}
	return rec, nil
}

const verificationWrites = `
write_probe() {
	if [ -z "$1" ] || ! ( : > "$1/gx-doctor-proof" ); then
		printf 'cannot write %s in the Codex sandbox (%s)\n' "$2" "$1" >&2
		exit 1
	fi
}
write_probe "$1" "workspace"
write_probe "$2" "gx check results"
write_probe "$3" "gx brief logs"
write_probe "$4" "checkout build scratch"
if ( : > "$5" ) 2>/dev/null; then
	printf 'sandbox unexpectedly allows writes outside the verification roots (%s)\n' "$5" >&2
	exit 1
fi
`

func checkVerificationSandbox(in Input) (string, bool) {
	if in.Probe.Err != "" {
		return in.Probe.Err, false
	}
	return "check and brief output and checkout build scratch are writable", true
}
