//go:build !gxfixture

package cleanup

// Only the fixture holds a scan or the clean job.
func heldInFixture(string) bool { return false }

func waitInFixture(string) {}

func waitJobInFixture(string) {}
