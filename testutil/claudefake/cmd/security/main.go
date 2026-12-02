// Command security is the fake macOS `security` that test servers and e2e
// fixtures put on PATH, so none of them reaches the real keychain.
package main

import (
	"os"

	"github.com/elentok/gx/testutil/claudefake"
)

func main() {
	os.Exit(claudefake.RunSecurity(os.Args[1:]))
}
