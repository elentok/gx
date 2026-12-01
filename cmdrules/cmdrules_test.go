package cmdrules

import "testing"

func TestBannedInTicket(t *testing.T) {
	t.Parallel()
	for _, command := range []string{
		"npx playwright test --list",
		"cd webui && npx vitest run src",
		"bunx tsc --noEmit",
		"pnpm exec vitest run",
		"pnpm -C webui exec tsc",
		"pnpm dlx create-thing",
		"CI=1 timeout 600 pnpm e2e",
		"pnpm -C webui run e2e",
		"gx brief go-test ./a 2>&1 | tail -5",
		"gx check | head",
	} {
		if BannedInTicket(command) == "" {
			t.Errorf("BannedInTicket(%q) = \"\", want a reason", command)
		}
	}
	for _, command := range []string{
		"npx",
		"pnpm exec",
		"pnpm -C webui run test",
		"pnpm run e2e:report",
		"rg 'npx vitest' webui",
		"gx brief -C webui vitest src",
		"gx check",
	} {
		if got := BannedInTicket(command); got != "" {
			t.Errorf("BannedInTicket(%q) = %q, want it allowed", command, got)
		}
	}
}
