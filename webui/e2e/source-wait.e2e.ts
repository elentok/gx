import { expect, landed, test } from "./fixture"
import { detail, fileAs, judges, results } from "./judgeHelpers"

// A follow-up filed from an unmerged epic waits for it; the server round trips, the sidebar and the
// fake judge cannot be seen together in a Go test. The wait rule itself is in the server's Go tests.

const resultOf = (page: import("@playwright/test").Page, tag: string) =>
  results(page).getByRole("button", { name: new RegExp(`^${tag} export`, "i") })

test("239. Source epic wait", async ({ page, start }) => {
  const fixture = await start("judge", {
    shape: "source",
    hold: true,
    config: { "execution-queue.max-judges": "8" },
  })
  const { epic, retro, chat, merged } = fixture.filers

  // Filings from the epic's agent, from its Retro and from a reporter wait; the plain chat and the
  // merged epic are judged at once.
  const fromEpic = await fileAs(fixture, epic, "alpha", "close fixed")
  const fromRetro = await fileAs(fixture, retro, "bravo", "close fixed")
  await fixture.forkHook("reporter-follow-up", true, "demo:legacy\n")
  await fileAs(fixture, chat, "charlie", "close fixed")
  await fileAs(fixture, merged, "delta", "close fixed")
  await page.evaluate(() => (window.location.hash = "#/follow-ups?project=demo"))
  await landed(page, /\/follow-ups/, "Follow-ups")
  await expect(resultOf(page, "charlie")).toBeVisible({ timeout: 30_000 })
  await expect(resultOf(page, "delta")).toBeVisible({ timeout: 30_000 })

  // Close on a waiting follow-up leaves no row, result or judge.
  const waiting = page.getByRole("region", { name: "Waiting" })
  await fileAs(fixture, epic, "echo", "close fixed")
  const echo = waiting.getByRole("button", { name: /^echo export/i })
  await echo.click()
  await detail(page).getByRole("link", { name: "Open follow-up" }).click()
  await page.getByRole("button", { name: "Close", exact: true }).click()
  const dialog = page.getByRole("dialog", { name: "Close follow-up" })
  await dialog.getByRole("button", { name: "Close follow-up" }).click()
  await expect(dialog).toHaveCount(0)
  await page.goBack()
  await landed(page, /\/follow-ups/, "Follow-ups")
  const noEcho = async () => {
    await expect(echo).toHaveCount(0)
    await expect(resultOf(page, "echo")).toHaveCount(0)
    expect((await judges(fixture)).filter((t) => /echo/i.test(t))).toEqual([])
  }

  // The Waiting list and the sidebar row name the epic.
  await expect(waiting.getByRole("button")).toHaveCount(3, { timeout: 30_000 })
  await noEcho()
  const waitsFor = async (name: RegExp, epicName: string) => {
    await waiting.getByRole("button", { name }).click()
    await expect(detail(page)).toContainText(`Waits for ${epicName}`)
  }
  await waitsFor(/^alpha export/i, "demo:checkout")
  await waitsFor(/^bravo export/i, "demo:checkout")
  await waitsFor(/^Reporter hook/, "demo:legacy")
  await expect(page.getByRole("complementary", { name: "Sidebar" })).toContainText(
    /3 follow-ups waiting for (checkout|legacy) and 1 more/,
  )

  // The source epic is recorded, and the filed body has no new section.
  for (const address of [fromEpic, fromRetro]) {
    const shown = await fixture.cli("tickets", "show", address)
    expect(shown).toContain("demo:checkout")
    expect([...shown.matchAll(/^## (.*)$/gm)].map((m) => m[1])).toEqual([
      "Source",
      "Problem",
      "Suggested fix",
      "Evidence",
    ])
  }
  expect((await judges(fixture)).length).toBe(2)

  // Merging the epic starts its judges, and the other epic's follow-up keeps waiting.
  await fixture.cli("server", "epics", "merge", "demo:checkout")
  await expect(resultOf(page, "alpha")).toBeVisible({ timeout: 30_000 })
  await expect(resultOf(page, "bravo")).toBeVisible({ timeout: 30_000 })
  await expect(waiting.getByRole("button")).toHaveCount(1)
  await waitsFor(/^Reporter hook/, "demo:legacy")
  await expect(page.getByRole("complementary", { name: "Sidebar" })).toContainText(
    /1 follow-up waiting for legacy/,
  )

  // Cancelling the other epic starts its judge.
  const raw = await fixture.readStoreFile("demo/legacy/ticket.md")
  await fixture.writeStoreFile(
    "demo/legacy/ticket.md",
    raw.replace("status: open", "status: cancelled"),
  )
  await expect(waiting.getByRole("button")).toHaveCount(0, { timeout: 30_000 })
  await expect(
    results(page).getByRole("button", { name: /^Reporter hook found a problem/ }),
  ).toBeVisible({ timeout: 30_000 })
  // Every wait has ended, and the closed one still has nothing.
  await noEcho()
})
