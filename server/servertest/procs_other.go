//go:build !darwin

package servertest

import "github.com/elentok/gx/nativerunner/proctable"

func platformTable() proctable.ProcessTable { return procfsTable{root: "/proc"} }
