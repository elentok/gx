// Package socketpath names the server's Unix socket. It has no dependencies, so
// clients can find the socket without importing the server.
package socketpath

import "path/filepath"

// FileName is the socket's file name inside the state dir.
const FileName = "server.sock"

// Path is where the server listens inside stateDir.
func Path(stateDir string) string { return filepath.Join(stateDir, FileName) }
