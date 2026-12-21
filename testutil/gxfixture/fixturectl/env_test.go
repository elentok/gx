package fixturectl

import (
	"bytes"
	"testing"
	"time"

	"github.com/elentok/gx/testutil/gxfixture/output"
)

func TestEnv_PrintsShellEnvOfRunningFixture(t *testing.T) {
	base := t.TempDir()
	writeRecord(t, base, "gxf1", `{"pid":11,"scenario":"ready","worktree":"/w/mine"}`)
	want := output.Output{PID: 11, WebURL: "http://127.0.0.1:1", Gx: "/bin/gx"}
	if err := WriteOutput(base+"/gxf1", want); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	err := printEnv(&buf, "11", "/w/mine", []string{base}, time.Minute, func() { t.Fatal("waited") })
	if err != nil {
		t.Fatal(err)
	}
	if buf.String() != want.ShellEnv() {
		t.Fatalf("printed %q, want %q", buf.String(), want.ShellEnv())
	}
}

func TestEnv_Refusals(t *testing.T) {
	base := t.TempDir()
	writeRecord(t, base, "gxf1", `{"pid":33,"scenario":"empty","worktree":"/w/mine"}`)
	writeRecord(t, base, "gxf2", `{"pid":44,"scenario":"empty","worktree":"/w/mine"}`)
	tests := []struct{ name, target, want string }{
		{"no match", "design", "no running fixture"},
		{"several matches", "empty", "33, 44"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			err := printEnv(&buf, tt.target, "/w/mine", []string{base}, time.Minute, func() { t.Fatal("waited") })
			if err == nil || !bytes.Contains([]byte(err.Error()), []byte(tt.want)) {
				t.Fatalf("err = %v, want it to contain %q", err, tt.want)
			}
			if buf.Len() != 0 {
				t.Fatalf("printed %q on error", buf.String())
			}
		})
	}
}
