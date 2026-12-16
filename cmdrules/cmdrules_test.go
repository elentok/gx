package cmdrules

import (
	"slices"
	"strings"
	"testing"
)

func TestPipedCommands(t *testing.T) {
	for _, tc := range []struct {
		command string
		want    []bool
	}{
		{"a | b", []bool{false, true}},
		{"a |& b", []bool{false, true}},
		{"a |\nb", []bool{false, true}},
		{"a || b", []bool{false, false}},
		{"a; b | c && d", []bool{false, false, true, false}},
		{"a | b | c", []bool{false, true, true}},
	} {
		var got []bool
		for _, c := range PipedCommands(tc.command) {
			got = append(got, c.Piped)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("PipedCommands(%q) piped = %v, want %v", tc.command, got, tc.want)
		}
	}
}

func TestPushWithoutRefspec(t *testing.T) {
	for _, tc := range []struct {
		command string
		want    bool
	}{
		{"git push", true},
		{"git push origin", true},
		{"git push -u", true},
		{"git push --force-with-lease origin", true},
		{"git -C /tmp/wt push", true},
		{"git -c k=v push", true},
		{"cd x && git push", true},
		{"echo hi\ngit push", true},
		{"git push origin research/foo", false},
		{"git push -u origin research/foo", false},
		{"git -C /tmp/wt push origin main", false},
		{"git push --all", false},
		{"git push --mirror origin", false},
		{`echo "git push"`, false},
		{"cat <<'EOF'\ngit push\nEOF", false},
		{"git pull", false},
	} {
		if got := PushWithoutRefspec(tc.command); got != tc.want {
			t.Errorf("PushWithoutRefspec(%q) = %v, want %v", tc.command, got, tc.want)
		}
	}
}

func TestUnquote(t *testing.T) {
	for _, tc := range []struct{ name, word, want string }{
		{"plain", "-run", "-run"},
		{"fully quoted", `"A B"`, "A B"},
		{"partly quoted", `-run='A|B'`, "-run=A|B"},
		{"other kind inside", `"it's"`, "it's"},
		{"escaped quote", `a\"b`, `a\"b`},
		{"escaped quote inside a run", `"a\"b"`, `a\"b`},
		{"backslash ends a single quoted run", `'a\'b`, `a\b`},
		{"empty quotes", `''`, ""},
		{"unclosed", `'a"b`, `a"b`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Unquote(tc.word); got != tc.want {
				t.Errorf("Unquote(%q) = %q, want %q", tc.word, got, tc.want)
			}
		})
	}
}

func TestWithoutQuotedText(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ name, in, want string }{
		{"plain", `echo "a > b" x`, `echo "" x`},
		{"escaped quote in double quotes", `echo "a \" <nil>" z`, `echo "" z`},
		{"backslash literal in single quotes", `echo 'a\' <nil>`, `echo '' <nil>`},
		{"escaped quote outside quotes", `echo \" > a`, `echo \" > a`},
		{"unclosed quote returns input", `echo it's > a`, `echo it's > a`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := WithoutQuotedText(tc.in); got != tc.want {
				t.Errorf("WithoutQuotedText(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestSubstitutions(t *testing.T) {
	for _, tc := range []struct {
		name, command string
		want          []string
	}{
		{"bare", `echo $(cat a)`, []string{"cat a"}},
		{"in double quotes", `echo "x $(cat a)"`, []string{"cat a"}},
		{"backticks", "x=`cat a`", []string{"cat a"}},
		{"nested parentheses", `echo $(echo (a) b)`, []string{"echo (a) b"}},
		{"single quotes hide it", `echo '$(cat a)'`, nil},
		{"comment hides it", "echo # $(cat a)", nil},
		{"apostrophe in a comment", "echo # it's\necho $(cat a)", []string{"cat a"}},
		{"unterminated", `echo $(cat a`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Substitutions(tc.command); !slices.Equal(got, tc.want) {
				t.Errorf("Substitutions(%q) = %q, want %q", tc.command, got, tc.want)
			}
		})
	}
}

func TestBannedInTicket(t *testing.T) {
	t.Parallel()
	for command, rule := range map[string]string{
		"npx playwright test --list":            "npx",
		"bunx tsc --noEmit":                     "bunx",
		"pnpm exec vitest run":                  "pnpm exec",
		"pnpm -C webui exec tsc":                "pnpm exec",
		"pnpm dlx create-thing":                 "pnpm dlx",
		"CI=1 timeout 600 pnpm e2e":             "pnpm e2e script",
		"pnpm -C webui run e2e":                 "pnpm e2e script",
		"gx brief go-test ./a 2>&1 | tail -5":   "clipping pipe",
		"gx check | head":                       "clipping pipe",
		"cd webui && pnpm exec playwright test": "cd before a runner",
		"cd webui; npx vitest run src":          "cd before a runner",
		"(cd webui && CI=1 pnpm test)":          "cd before a runner",
		"cd a && go test ./...":                 "cd before a runner",
		"cd a && make":                          "cd before a runner",
		"cd a && gx brief tsc":                  "cd before a runner",
	} {
		if got := BannedInTicket(command); !strings.Contains(got, rule) {
			t.Errorf("BannedInTicket(%q) = %q, want it to name %q", command, got, rule)
		}
	}
	for _, command := range []string{
		"npx",
		"bunx",
		"pnpm dlx",
		"pnpm exec",
		"pnpm -C webui run test",
		"pnpm run e2e:report",
		"rg 'npx vitest' webui",
		"gx brief -C webui vitest src",
		"gx check",
		"cd webui && ls",
		"cd webui && makefile-lint",
	} {
		if got := BannedInTicket(command); got != "" {
			t.Errorf("BannedInTicket(%q) = %q, want it allowed", command, got)
		}
	}
}
