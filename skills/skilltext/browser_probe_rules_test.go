package skilltext

import "testing"

func TestBrowserProbeRules_WriterPinsPlaywrightVersion(t *testing.T) {
	checkAnchors(t, "gx-to-tickets/writer.md", "Playwright npm package", "ls ~/Library/Caches/ms-playwright", "pnpm add -D playwright@<version>")
}

func TestBrowserProbeRules_ProbeScriptsFailFastAndStopFixture(t *testing.T) {
	checkAnchors(t, "gx-ui-check/SKILL.md", "Hand-built Playwright scripts", "launch({ timeout: 15000 })", "`try`/`finally`", "shorter than the tool timeout", "gxfixture stop <pid>")
}
