// Command claude is the scripted fake claude that fixtures put first on PATH.
// See package readfake.
package main

import (
	"os"

	"github.com/elentok/gx/testutil/readfake"
)

func main() { os.Exit(readfake.RunClaude()) }
