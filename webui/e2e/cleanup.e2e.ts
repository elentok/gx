import { execFileSync } from "node:child_process"
import { access, unlink, writeFile } from "node:fs/promises"
import { join } from "node:path"
import { withState } from "./diagnostics"
import { expect, nav, openMenu, renderedText, sessionRows, test } from "./fixture"
import type { Page } from "@playwright/test"

// The Cleanup item's name gains a count once every project is scanned.
const cleanupItem = { name: /^Cleanup/ }

// The sidebar re-renders as the route changes, which can detach the open menu; reopen until the click lands.
const openCleanup = async (page: Page) => {
  await expect(async () => {
    await openMenu(page)
    await page.getByRole("menuitem", cleanupItem).click({ timeout: 3_000 })
  }).toPass()
}

const exists = (path: string) =>
  access(path).then(
    () => true,
    () => false,
  )

// Row rendering and grouping are in webui/src/cleanup/*.test.tsx and the server's rules in server/cleanup; this
// flow covers what needs the real server: the gear menu count, the all-projects list, the agent, the code-review
// ticket and the clean job.
test.describe("198. Cleanup", () => {
  test("gear menu count, projects, agent, code review, clean", async ({ page, start }) => {
    const fixture = await start("cleanup-list")
    const root = join(fixture.repo, "..")
    const worktree = (name: string) => join(fixture.repo, ".worktrees", name)
    const branches = () =>
      execFileSync("git", ["-C", fixture.repo, "branch", "--format=%(refname:short)"])
        .toString()
        .split("\n")
    // An empty hold stops the clean job before every row.
    const jobHold = join(root, "cleanup-job-hold")
    await writeFile(jobHold, "")

    const pageState = async () =>
      `Cleanup page body:\n${await renderedText(page.locator("body"), 2_000).catch(
        (e: Error) => `(page body not readable: ${e.message})`,
      )}`

    const safe = page.getByRole("region", nav("Safe to remove"))
    const unclear = page.getByRole("region", nav("Unclear"))
    const row = (name: string) => unclear.getByRole("listitem").filter({ hasText: name })
    const project = page.getByRole("combobox", nav("Project"))
    const notesChat = safe.getByText("notes-chat", { exact: true })
    const cleanButton = page.getByRole("button", { name: /^Clean up \d+ items?$/ })
    const dialog = page.getByRole("dialog")

    await test.step("menu count", async () => {
      const item = page.getByRole("menuitem", { name: /^Cleanup.*\d+ safe/ })
      await withState("safe count missing in the menu", pageState, async () => {
        await expect(async () => {
          await openMenu(page)
          await expect(item).toBeVisible({ timeout: 2_000 })
        }).toPass()
      })
      const count = /(\d+) safe/.exec((await item.textContent())!)![1]
      await item.click()
      await expect(page.getByRole("heading", { name: "Cleanup", level: 1 })).toBeVisible()
      await expect(safe.getByRole("heading")).toHaveText(`Safe to remove · ${count}`)
    })

    await test.step("all projects, phone", async () => {
      await expect(project).toHaveValue("")
      await withState("a project's rows missing", pageState, async () => {
        await expect(row("dirty-wt")).toBeVisible()
        await expect(row("shipped-epic")).toBeVisible()
      })
      await safe.getByRole("button", { name: /^Chats/ }).click()
      await expect(notesChat).toBeVisible()
      const wide = page.viewportSize()!
      await page.setViewportSize({ width: 390, height: 844 })
      await expect(cleanButton).toBeInViewport()
      await page.setViewportSize(wide)
    })

    await test.step("one project", async () => {
      await project.selectOption("second")
      await expect(page).toHaveURL(/\?project=second$/)
      await expect(row("shipped-epic")).toBeVisible()
      await expect(row("dirty-wt")).toHaveCount(0)
      await expect(notesChat).toHaveCount(0)
      await project.selectOption("")
    })

    await test.step("agent", async () => {
      await unclear.getByRole("button", nav("Ask an agent about demo")).click()
      await withState("running agent missing", pageState, async () => {
        await expect(unclear.getByText("Agent running on demo")).toBeVisible()
        await expect(unclear.getByRole("link", nav("Open its chat"))).toBeVisible()
      })
      await expect(unclear.getByRole("button", nav("Ask an agent about demo"))).toHaveCount(0)
      const advised = row("dirty-wt")
      await expect(advised).toContainText("Keep")
      await expect(advised).toContainText("Sample advice from the fixture.")
      await expect(advised.getByRole("checkbox", { name: /^Tick .*dirty-wt$/ })).not.toBeChecked()
    })

    await test.step("add code review", async () => {
      const reviews = async () =>
        (await fixture.cli("tickets", "show", "second:shipped-epic", "--brief"))
          .split("\n")
          .filter((l) => /code.review/i.test(l))
      expect(await reviews()).toHaveLength(0)
      const addReview = unclear.getByRole("button", nav("Add code review"))
      await addReview.click()
      await withState("epic row is still listed after its code review", pageState, async () => {
        await expect(row("shipped-epic")).toHaveCount(0)
      })
      const added = await reviews()
      expect(added).toHaveLength(1)
      expect(added[0]).toContain("open")
    })

    await test.step("cancel", async () => {
      await cleanButton.click()
      await dialog.getByRole("button", nav("Cancel")).click()
      await expect(dialog).toHaveCount(0)
      expect(await exists(worktree("dirty-wt"))).toBe(true)
      expect(await exists(worktree("idle-wt"))).toBe(true)
    })

    const running = page.getByRole("status").filter({ hasText: /^Cleaning \d+ of \d+…/ })

    await test.step("clean, held", async () => {
      await row("dirty-wt")
        .getByRole("checkbox", { name: /^Tick .*dirty-wt$/ })
        .check()
      await cleanButton.click()
      await expect(dialog).toContainText("Lost for good:")
      await expect(dialog).toContainText(/dirty-wt: Uncommitted changes in 1 file/)
      await dialog.getByRole("button", nav("Clean up")).click()
      await withState("running status missing", pageState, async () => {
        await expect(running).toBeFocused()
      })
    })

    await test.step("leave and come back", async () => {
      await openMenu(page)
      await page.getByRole("menuitem", nav("Tips")).click()
      await expect(page.getByRole("heading", { name: "Tips" })).toBeVisible()
      await openCleanup(page)
      await withState("running status missing on return", pageState, async () => {
        await expect(running).toBeVisible()
      })
      await expect(cleanButton).toHaveCount(0)
    })

    await test.step("released", async () => {
      await unlink(jobHold)
      // A seeded ref lock keeps merged-02. Each git row scans the repo, so the end takes a while.
      await withState("result line missing", pageState, async () => {
        await expect(
          page.getByRole("status").filter({ hasText: /^Removed \d+ items\. 1 stayed/ }),
        ).toBeVisible({ timeout: 30_000 })
      })
      await expect(
        safe
          .getByRole("listitem")
          .filter({ hasText: "merged-02" })
          .getByText("Not removed: A git lock file is in the way"),
      ).toBeVisible()
      expect(await exists(worktree("dirty-wt"))).toBe(false)
      expect(await exists(worktree("idle-wt"))).toBe(false)
      const left = branches()
      for (const gone of ["dirty-wt", "merged-01"]) expect(left).not.toContain(gone)
      // A clean worktree of an unmerged branch goes, and its branch stays.
      for (const kept of ["idle-wt", "prototype/sketch"]) expect(left).toContain(kept)
      expect(await sessionRows(fixture, "quiet-chat")).toHaveLength(0)

      await page.evaluate(() => (window.location.hash = "#/archive"))
      await expect(page.locator('li[aria-label="landed-epic"]')).toBeVisible()
    })
  })
})
