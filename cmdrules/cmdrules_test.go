package cmdrules

import (
	"strings"
	"testing"
)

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
