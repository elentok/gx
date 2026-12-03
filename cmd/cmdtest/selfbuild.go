package cmdtest

import (
	"os"
	"testing"

	"github.com/elentok/gx/selfbuild"
	"github.com/elentok/gx/testutil"
)

// GxCheckout is a git repo whose go.mod declares gx's module.
func GxCheckout(t *testing.T) string {
	t.Helper()
	repo := testutil.TempRepo(t)
	testutil.WriteFile(t, repo, "go.mod", "module "+selfbuild.Module+"\n")
	return repo
}

// claimScript answers `gx claim-commands` as a checkout build that knows every
// command but the ones named nosuch.
const claimScript = `#!/bin/sh
case "$(cat)" in
*'"nosuch"'*) echo '{"problems":[{"words":["tickets","nosuch"],"text":"no such command \"nosuch\""}]}' ;;
*) echo '{"problems":[]}' ;;
esac
`

// ClaimDelegation is a delegation whose build writes script in place of gx, or
// claimScript when script is empty. built, when set, gets each built path.
func ClaimDelegation(script string, built *[]string) *selfbuild.Delegation {
	if script == "" {
		script = claimScript
	}
	return &selfbuild.Delegation{
		Executable: "/usr/local/bin/gx",
		Build: func(_, out string) error {
			if built != nil {
				*built = append(*built, out)
			}
			return os.WriteFile(out, []byte(script), 0o755)
		},
	}
}

// FakeDelegation delegates as an installed gx run with args would, but its
// build only writes a script: it prints what reached it, copies stdin and exits
// with FakeCheckoutExit.
func FakeDelegation(args ...string) *selfbuild.Delegation {
	return &selfbuild.Delegation{
		Args:       args,
		Executable: "/usr/local/bin/gx",
		Build: func(_, out string) error {
			script := "#!/bin/sh\n" +
				"echo \"args=$*\"\necho \"cwd=$(pwd -P)\"\necho \"path0=${PATH%%:*}\"\necho \"self=$(dirname \"$0\")\"\n" +
				"cat\necho to-stderr >&2\nexit 7\n"
			return os.WriteFile(out, []byte(script), 0o755)
		},
	}
}

// FakeCheckoutExit is the exit code of the binary FakeDelegation builds.
const FakeCheckoutExit = 7
