import { expect, test } from "./fixture"
import type { Fixture } from "./fixture"
import type { Page } from "@playwright/test"

// Server round trips, SSE, the fake judge and restarts, which vitest and Go tests cannot see together.
// The Problem's first line is the title, and the directive line makes the fake judge pick the result.
const body = (tag: string, directive: string) =>
  `---\ncategory: bug\n---\n\n## Source\n\nthe fixture\n\n## Problem\n\n${tag} export misbehaves.\n\njudge: ${directive}\n\n## Suggested fix\n\nGuard it.\n\n## Evidence\n\nSeen in the fixture.\n`

/** Files a follow-up and returns its address. */
const file = async (fixture: Fixture, project: string, tag: string, directive: string) =>
  (
    await fixture.cliInput(
      body(tag, directive),
      "tickets",
      "follow-up",
      "add",
      `${project}:follow-ups`,
      "--body",
      "-",
    )
  ).trim()

/** The titles of the judge One-offs, newest first. */
const judges = async (fixture: Fixture) =>
  (
    JSON.parse(await fixture.cli("server", "one-offs", "--type", "judge", "--json")) as {
      one_offs: Array<{ title: string }>
    }
  ).one_offs.map((o) => o.title)

const openFollowUps = async (page: Page) => {
  await page.getByRole("button", { name: "Follow-ups", exact: true }).click()
  await expect(page.getByRole("heading", { name: "Follow-ups", level: 1 })).toBeVisible()
}

const results = (page: Page) => page.getByRole("region", { name: "Results" })
const detail = (page: Page) => page.locator('[data-mock-part="detail"]')

/** Opens the result row of the follow-up filed with `tag`, and returns its ticket page address. */
const openResult = async (page: Page, tag: string) => {
  await results(page)
    .getByRole("button", { name: new RegExp(`^${tag} export`, "i") })
    .click()
  await expect(detail(page)).toContainText(`${tag} export misbehaves`, { ignoreCase: true })
}

test("234. Judge journey: closes", async ({ page, start }) => {
  const fixture = await start("judge", {
    shape: "run",
    config: { "execution-queue.max-judges": "8" },
  })
  await openFollowUps(page)

  // A filed follow-up gets a judge with no reload, and it lists one judge per follow-up.
  await file(fixture, "demo", "alpha", "close fixed")
  await expect(results(page).getByRole("button")).toHaveCount(1)
  await openResult(page, "alpha")
  await expect(detail(page)).toContainText("Closed as fixed")
  await expect(detail(page)).toContainText("The fake judge checked the code.")
  const titles = await judges(fixture)
  expect(titles.filter((t) => t.includes("Alpha"))).toHaveLength(1)
  // The seeded asking follow-up's judge is the other one.
  expect(titles).toHaveLength(2)

  for (const [tag, directive] of [
    ["bravo", "close obsolete"],
    ["charlie", "close duplicate follow-up"],
    ["delta", "close duplicate unbuilt"],
    ["echo", "close duplicate backlog"],
  ])
    await file(fixture, "demo", tag, directive)
  await expect(results(page).getByRole("button")).toHaveCount(5, { timeout: 30_000 })
  await openResult(page, "bravo")
  await expect(detail(page)).toContainText("Closed as obsolete")
  for (const [tag, kept] of [
    ["charlie", "demo:follow-ups/1001"],
    ["delta", "demo:fixes/01"],
    ["echo", "demo:ideas/01"],
  ]) {
    await openResult(page, tag)
    await expect(detail(page)).toContainText("Closed as duplicate")
    await expect(detail(page)).toContainText(kept)
  }

  // The "seen again" note is on the older follow-up, the unbuilt ticket and the Backlog ticket.
  for (const kept of ["demo:follow-ups/1001", "demo:fixes/01", "demo:ideas/01"])
    expect(await fixture.cli("tickets", "show", kept)).toMatch(/Seen again in demo:follow-ups\/\d+/)
  // The archived follow-ups keep the close reason.
  expect(await fixture.cli("tickets", "show", "demo:follow-ups-archived/01")).toContain(
    "reason: fixed",
  )
  expect(await fixture.cli("tickets", "show", "demo:follow-ups-archived/03")).toContain(
    "reason: duplicate",
  )
})
