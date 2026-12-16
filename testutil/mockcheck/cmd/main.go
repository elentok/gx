// Command mockcheck validates a mock check's result file; see mockcheck.Validate.
//
//	go run ./testutil/mockcheck/cmd <results-file>
package main

import (
	"fmt"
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
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: mockcheck <results-file>")
		os.Exit(2)
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	problems, viewed := mockcheck.Validate(string(data))
	for _, v := range viewed {
		fmt.Println(v)
	}
	for _, p := range problems {
		fmt.Fprintln(os.Stderr, p)
	}
	if mockcheck.HasPass(string(data)) {
		if root := gitRoot(); root == "" {
			fmt.Fprintln(os.Stderr, "no git root found: build freshness check skipped")
		} else if stale := mockcheck.StaleBuild(filepath.Join(root, "webui")); stale != "" {
			problems = append(problems, stale)
			fmt.Fprintln(os.Stderr, stale)
		}
	}
	if len(problems) > 0 {
		os.Exit(1)
	}
}
