// Command spendspeed times the Spend reads and one poll pass on a seeded
// machine and exits non-zero when a median is over its limit.
//
//	go run ./testutil/spendspeed/cmd              full-size seed
//	go run ./testutil/spendspeed/cmd --small      a few records, for a quick look
//
// It starts its own fixture server; never run it against the live server.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/elentok/gx/testutil/spendspeed"
)

func main() {
	small := flag.Bool("small", false, "use the small seed")
	flag.Parse()
	shape := "speed"
	if *small {
		shape = "speed-small"
	}
	if err := run(shape); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(shape string) error {
	f, err := spendspeed.Start(context.Background(), shape)
	if err != nil {
		return err
	}
	defer f.Stop()
	failed, err := spendspeed.Check(os.Stdout, f.Measures())
	if err != nil {
		return err
	}
	if len(failed) > 0 {
		return fmt.Errorf("over the limit: %v", failed)
	}
	return nil
}
