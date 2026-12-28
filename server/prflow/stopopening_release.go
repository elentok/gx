//go:build !gxfixture

package prflow

import "net/http"

// heldInFixture adds no hold in a release build.
func heldInFixture(stop http.HandlerFunc) http.HandlerFunc { return stop }
