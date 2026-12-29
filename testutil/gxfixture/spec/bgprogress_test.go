package spec

import "testing"

func TestBgProgressScenario_CodexCellsSettleAfterItems(t *testing.T) {
	t.Parallel()
	sc, ok := BgProgressScenario("codex")
	if !ok || len(sc.Sessions) != 2 {
		t.Fatalf("codex shape = %v, %d sessions, want 2", ok, len(sc.Sessions))
	}
	items, cells := sc.Sessions[0], sc.Sessions[1]
	if items.Key != BgKeyCodexItems || cells.Key != BgKeyCodexCells || cells.SettleAfter != BgKeyCodexItems {
		t.Fatalf("sessions = %q then %q settling after %q, want %q then %q after it",
			items.Key, cells.Key, cells.SettleAfter, BgKeyCodexItems, BgKeyCodexCells)
	}
}
