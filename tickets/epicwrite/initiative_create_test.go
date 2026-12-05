package epicwrite

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/elentok/gx/tickets"
	"github.com/elentok/gx/tickets/schema"
)

func TestCreateInitiative(t *testing.T) {
	tests := []struct {
		name, prompt, findings, want string
	}{
		{
			name:     "findings follow the prompt",
			prompt:   "make it fast\n\n## Why\nslow",
			findings: "## Facts\n- one",
			want:     "make it fast\n\n### Why\nslow\n\n### Agent's findings (suggestions, not decisions)\n\n### Facts\n- one",
		},
		{
			name:   "no findings, no findings heading",
			prompt: "make it fast",
			want:   "make it fast",
		},
		{
			name:   "images list stays byte for byte",
			prompt: "see this\n\nImages:\n- /tmp/a b.png\n-  /tmp/c.png  ",
			want:   "see this\n\nImages:\n- /tmp/a b.png\n-  /tmp/c.png  ",
		},
		{
			name:   "a leading frontmatter block stays text",
			prompt: "---\nkind: map\nstatus: draft\n---\nidea",
			want:   "---\nkind: map\nstatus: draft\n---\nidea",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := t.TempDir()

			path, err := CreateInitiative(t.TempDir(), root, "demo", tt.prompt, tt.findings)
			if err != nil {
				t.Fatal(err)
			}

			if path != filepath.Join(root, "demo") {
				t.Errorf("path = %q", path)
			}
			epic := tickets.LoadEpicTicketMD(path)
			if !epic.IsInitiative || epic.Status != "open" {
				t.Errorf("IsInitiative = %v status = %q", epic.IsInitiative, epic.Status)
			}
			_, sections := schema.SplitSections(epic.Body)
			if len(sections) != 1 || sections[0].Name != "Initial prompt" {
				t.Fatalf("sections = %+v, want only Initial prompt", sections)
			}
			if got := strings.Trim(sections[0].Content, "\n"); got != tt.want {
				t.Errorf("content = %q, want %q", got, tt.want)
			}
		})
	}
}
