package check

import (
	"reflect"
	"strings"
	"testing"

	"github.com/elentok/gx/testutil"
)

func TestSizeLimitsAt(t *testing.T) {
	const rule = `{"per":"dir","files":["**/*.go"],"exclude":["**/*_test.go"],"max-lines":9}`
	parsed := []SizeRule{{Per: SizePerDir, Files: []string{"**/*.go"}, Exclude: []string{"**/*_test.go"}, MaxLines: 9}}
	cases := []struct {
		name, main string
		want       *SizeLimits
		wantErr    string
	}{
		{name: "no main file"},
		{name: "no key", main: `{"$schema":"s"}`},
		{name: "default warn-below", main: `{"size-limits":{"rules":[` + rule + `]}}`, want: &SizeLimits{WarnBelow: 100, Rules: parsed}},
		{name: "warn-below", main: `{"size-limits":{"warn-below":5,"rules":[` + rule + `]}}`, want: &SizeLimits{WarnBelow: 5, Rules: parsed}},
		{name: "invalid JSON", main: `{`, wantErr: "invalid JSON"},
		{name: "null", main: `{"size-limits":null}`, wantErr: "want an object"},
		{name: "not an object", main: `{"size-limits":3}`, wantErr: "size-limits: "},
		{name: "unknown field", main: `{"size-limits":{"max":1}}`, wantErr: `unknown field "max"`},
		{name: "no rules", main: `{"size-limits":{}}`, wantErr: "rules is empty"},
		{name: "negative warn-below", main: `{"size-limits":{"warn-below":-1,"rules":[` + rule + `]}}`, wantErr: "warn-below"},
		{name: "bad per", main: `{"size-limits":{"rules":[{"per":"package","files":["a"],"max-lines":1}]}}`, wantErr: `rules[0]: per`},
		{name: "no files", main: `{"size-limits":{"rules":[{"per":"file","max-lines":1}]}}`, wantErr: "rules[0]: files"},
		{name: "empty glob", main: `{"size-limits":{"rules":[{"per":"file","files":[""],"max-lines":1}]}}`, wantErr: "rules[0]: empty glob"},
		{name: "no max-lines", main: `{"size-limits":{"rules":[{"per":"file","files":["a"]}]}}`, wantErr: "rules[0]: max-lines"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if tc.main != "" {
				testutil.WriteFile(t, root, MainConfigPath, tc.main)
			}
			got, err := SizeLimitsAt(root)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || strings.Contains(err.Error(), "\n") {
					t.Fatalf("err = %v, want one line with %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, %v, want %+v", got, err, tc.want)
			}
		})
	}
}
