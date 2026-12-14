import { expect, nav, test } from "./fixture"

const EPIC = "#/e/demo:dirty-epic"

// Only flow on a real dirty trunk: the click runs real git stash and merge, starts the conflict ticket, and the page flips to Running with the Resolve text.
// --hold freezes the worker on the conflict ticket, so the epic stays mid-run.
test("59. Stash, merge and restore", async ({ page, start }) => {
  const fixture = await start("dirty-trunk", { hold: true })
  await page.evaluate((hash) => (location.hash = hash), EPIC)

  await page.getByRole("button", nav("Stash, merge and restore")).click()

  await expect(page.getByText("Resolve the conflicts on main")).toBeVisible()
  await expect(page.getByTestId("stats-line")).toHaveText(/^Running · /)
  await expect(page.getByRole("button", nav("Stash, merge and restore"))).toHaveCount(0)
  await expect(page.getByText("Awaiting merge")).toHaveCount(0)
  await expect(page.getByText("Finished", { exact: true })).toHaveCount(0)

  await fixture.release()
})
