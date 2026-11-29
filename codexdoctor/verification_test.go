package codexdoctor

import (
	"strings"
	"testing"
)

const verificationCodex = `
[ "$1" = sandbox ] || exit 9
for arg do
	case "$arg" in
		sandbox_workspace_write.exclude_slash_tmp=true) no_slash_tmp=1 ;;
		sandbox_workspace_write.exclude_tmpdir_env_var=true) no_tmp_env=1 ;;
		sandbox_workspace_write.writable_roots=*check*brief*checkout-bin*) roots=1 ;;
	esac
done
[ "$no_slash_tmp$no_tmp_env$roots" = 111 ] || exit 8
while [ "$1" != -- ]; do shift; done
shift
# A directory at the probe file path models a denied write without needing
# the test runner itself to start a nested sandbox.
case "$FAKE_DENIAL" in
	check) mkdir "$6/gx-doctor-proof" "$9" ;;
	outside) mkdir "$9" ;;
	esac
exec "$@"
`

func TestVerificationSandboxChecksExpectedWriteBoundaries(t *testing.T) {
	for _, tt := range []struct {
		name, denial, want string
		pass               bool
	}{
		{"only verification roots writable", "outside", "checkout build scratch are writable", true},
		{"check denied", "check", "cannot write gx check results", false},
		{"outside check allowed", "", "unexpectedly allows writes outside the verification roots", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			drivers := NewDrivers(fakeEnv(t, verificationCodex, "FAKE_DENIAL="+tt.denial))
			rec, err := drivers.Session(VerificationSandboxSession)
			if err != nil {
				t.Fatal(err)
			}
			if detail, ok := checkVerificationSandbox(Input{Recording: rec}); ok != tt.pass || !strings.Contains(detail, tt.want) {
				t.Errorf("check = %q, %v, want %q, %v", detail, ok, tt.want, tt.pass)
			}
		})
	}
}
