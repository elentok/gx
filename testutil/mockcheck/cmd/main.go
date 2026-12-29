// Command mockcheck validates a mock check's result file; see mockcheck.Validate.
//
//	go run ./testutil/mockcheck/cmd <results-file>
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/elentok/gx/testutil/mockcheck"
)

// gitRoot walks up from the working directory to the first one holding .git
// (a directory, or a file in a worktree). It returns "" outside a repository.
func gitRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run checks the result file named by args and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: mockcheck <results-file>")
		return 2
	}
	data, err := os.ReadFile(args[0])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	problems, viewed := mockcheck.Validate(string(data))
	for _, v := range viewed {
		fmt.Fprintln(stdout, v)
	}
	for _, p := range problems {
		fmt.Fprintln(stderr, p)
	}
	if mockcheck.HasPass(string(data)) {
		if root := gitRoot(); root == "" {
			fmt.Fprintln(stderr, "no git root found: build freshness check skipped")
		} else if stale := mockcheck.StaleBuild(filepath.Join(root, "webui")); stale != "" {
			problems = append(problems, stale)
			fmt.Fprintln(stderr, stale)
		}
	}
	pass, fail, unchecked := mockcheck.Summary(string(data))
	fmt.Fprintf(stdout, "mockcheck: %d pass, %d fail, %d unchecked\n", pass, fail, unchecked)
	if len(problems) > 0 || fail > 0 {
		return 1
	}
	return 0
}
