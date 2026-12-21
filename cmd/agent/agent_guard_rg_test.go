package agent

import "testing"

func TestScanRgArgs(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		args []string
		want rgScan
	}{
		{"h in a cluster", []string{"-nh", "pat"}, rgScan{sawShortH: true, sawNoSearch: true, positional: 1}},
		{"h after n", []string{"-hn", "pat"}, rgScan{sawShortH: true, sawNoSearch: true, positional: 1}},
		{"value flag ends the cluster", []string{"-ie", "foo"}, rgScan{hasPatternFlag: true}},
		{"h after a value flag is its value", []string{"-Ah", "pat"}, rgScan{positional: 1}},
		{"f after A is A's value", []string{"-Af", "pats"}, rgScan{positional: 1}},
		{"V is no-search, not h", []string{"-V"}, rgScan{sawNoSearch: true}},
		{"double dash counts the rest", []string{"--", "-h", "a"}, rgScan{positional: 2}},
		{"regexp skips its value", []string{"--regexp", "-h"}, rgScan{hasPatternFlag: true}},
		{"glob value is still read for h", []string{"--glob", "-h", "pat"}, rgScan{sawShortH: true, positional: 1}},
		{"glob value V sets no no-search", []string{"pat", "--glob", "-V"}, rgScan{positional: 1}},
		{"glob value e sets no pattern flag", []string{"--glob", "-e", "pat"}, rgScan{positional: 1}},
		{"glob with equals", []string{"--glob=x", "pat"}, rgScan{positional: 1}},
		{"no-search long flag", []string{"--files"}, rgScan{sawNoSearch: true}},
		{"redirect word is skipped", []string{"pat", ">", "out"}, rgScan{positional: 1}},
		{"redirect attached", []string{"pat", "2>/dev/null"}, rgScan{positional: 1}},
		{"path given", []string{"pat", "."}, rgScan{positional: 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := scanRgArgs(tc.args); got != tc.want {
				t.Errorf("scanRgArgs(%q) = %+v, want %+v", tc.args, got, tc.want)
			}
		})
	}
}
