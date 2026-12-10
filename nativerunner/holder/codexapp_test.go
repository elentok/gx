package holder

import (
	"slices"
	"testing"
)

func TestCodexRemoteArgsPreserveLaunchPolicy(t *testing.T) {
	const endpoint = "unix:///tmp/example.sock"
	const roots = `sandbox_workspace_write.writable_roots=["/workspace/git","/workspace/tickets"]`
	args := []string{"--no-daemon",
		"--approve-for-me", "--dangerously-bypass-hook-trust", "-c", "sandbox_workspace_write.network_access=true",
		"-c", roots, "-c", "features.default_mode_request_user_input=true", "--model", "gpt-test"}
	remote, server, err := codexRemoteArgs(args, endpoint)
	if err != nil {
		t.Fatal(err)
	}
	wantRemote := []string{"--remote", endpoint, "--approve-for-me", "--dangerously-bypass-hook-trust",
		"-c", "features.default_mode_request_user_input=true", "--model", "gpt-test"}
	wantServer := []string{"--approve-for-me", "--dangerously-bypass-hook-trust",
		"-c", "sandbox_workspace_write.network_access=true", "-c", roots, "-c", "features.default_mode_request_user_input=true",
		"-c", `model="gpt-test"`, "app-server", "--listen", endpoint}
	if !slices.Equal(remote, wantRemote) || !slices.Equal(server, wantServer) {
		t.Fatalf("remote = %q, server = %q; want remote %q, server %q", remote, server, wantRemote, wantServer)
	}
}
