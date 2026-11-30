package schema

import "testing"

func TestUpdateSectionRewritesOnlyNamedSection(t *testing.T) {
	body := "# Title\n\nintro\n\n## Problem\n\nbroken\n\n##  Evidence \n\nold\n\n### Detail\n\n## Comments\n\nhi\n"

	var got string
	updated := UpdateSection(body, "Evidence", func(content string) string {
		got = content
		return "\nnew\n"
	})

	if want := "\nold\n\n### Detail\n"; got != want {
		t.Errorf("content passed to rewrite = %q, want %q", got, want)
	}
	want := "# Title\n\nintro\n\n## Problem\n\nbroken\n\n##  Evidence \n\nnew\n\n## Comments\n\nhi\n"
	if updated != want {
		t.Errorf("updated = %q, want %q", updated, want)
	}
}

func TestUpdateSectionWithoutSectionReturnsBodyUnchanged(t *testing.T) {
	body := "\n## Problem\n\nbroken\n"

	updated := UpdateSection(body, "Evidence", func(string) string {
		t.Error("rewrite called for a missing section")
		return "new"
	})

	if updated != body {
		t.Errorf("updated = %q, want %q", updated, body)
	}
}

func TestAppendToSection(t *testing.T) {
	cases := []struct{ name, body, want string }{
		{
			name: "empty section",
			body: "intro\n## Evidence\n\n## Comments\n",
			want: "intro\n## Evidence\n\nentry\n\n## Comments\n",
		},
		{
			name: "filled section",
			body: "intro\n## Evidence\n\nold\n\n## Comments\n",
			want: "intro\n## Evidence\n\nold\n\nentry\n\n## Comments\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := AppendToSection(tc.body, "Evidence", "entry"); got != tc.want {
				t.Errorf("AppendToSection = %q, want %q", got, tc.want)
			}
		})
	}
}
