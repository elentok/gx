package agentlog_test

import (
	"bufio"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/agentlog"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func TestRender_Images(t *testing.T) {
	t.Parallel()
	// "aGVsbG8gaW1hZ2U=" decodes to the 11 bytes of "hello image".
	const image = `{"type":"image","source":{"type":"base64","media_type":"image/png","data":"aGVsbG8gaW1hZ2U="}}`
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{
			"image-only tool result",
			`[{"type":"tool_result","content":[` + image + `]}]`,
			"[tool-result] [image: image/png, 11 bytes]",
		},
		{
			"text and image in order",
			`[{"type":"tool_result","content":[{"type":"text","text":"before"},` + image + `]}]`,
			"[tool-result] before [image: image/png, 11 bytes]",
		},
		{"user image", `[` + image + `]`, "[prompt] [image: image/png, 11 bytes]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := agentlog.Render([]byte(`{"type":"user","message":{"content":` + tt.content + `}}`))
			if len(got) != 1 || got[0] != tt.want {
				t.Errorf("Render = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRender_Golden(t *testing.T) {
	for _, name := range []string{"out", "transcript"} {
		t.Run(name, func(t *testing.T) {
			f, err := os.Open(filepath.Join("testdata", name+".jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			var got []string
			sc := bufio.NewScanner(f)
			for sc.Scan() {
				got = append(got, agentlog.Render(sc.Bytes())...)
			}
			if err := sc.Err(); err != nil {
				t.Fatal(err)
			}
			text := strings.Join(got, "\n") + "\n"

			golden := filepath.Join("testdata", name+".golden")
			if *update {
				if err := os.WriteFile(golden, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatal(err)
			}
			if text != string(want) {
				t.Errorf("render mismatch (run with -update to accept)\ngot:\n%s\nwant:\n%s", text, want)
			}
		})
	}
}
