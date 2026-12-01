package ticketspec

import (
	"maps"
	"slices"
	"testing"

	"github.com/elentok/gx/testutil"
)

func TestLoadFlowCatalog_ReadsEntriesAndTestTitles(t *testing.T) {
	root := t.TempDir()
	if LoadFlowCatalog(root) != nil {
		t.Error("no catalog: want nil")
	}
	testutil.WriteFile(t, root, "webui/e2e/CATALOG.md",
		"## 1. Old heading\n\n- **2. Bullet:**\n- **`a.e2e.ts`:** **3. First**; **4. Second.**\n  - 99 rows, in 2024. Then more.\n")
	testutil.WriteFile(t, root, "webui/e2e/a.e2e.ts",
		"test(\"5. Five\", async () => {})\ntest.slow(\n  \"6. Six\", async () => {})\ntest(`7. Seven`, fn)\nlatest(\"8. not a test\")\n")
	got := slices.Sorted(maps.Keys(LoadFlowCatalog(root)))
	if want := []int{1, 2, 3, 4, 5, 6, 7}; !slices.Equal(got, want) {
		t.Errorf("flows = %v, want %v", got, want)
	}
}
