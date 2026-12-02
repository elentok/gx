import { expect, test } from "./fixture"
import type { Fixture } from "./fixture"
import type { Page } from "@playwright/test"
import { writeFile } from "node:fs/promises"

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
  // The first click can land while the page still loads, so the click and the heading retry together.
  await expect(async () => {
    await page.getByRole("button", { name: "Follow-ups", exact: true }).click({ timeout: 2_000 })
    await expect(page.getByRole("heading", { name: "Follow-ups", level: 1 })).toBeVisible({
      timeout: 2_000,
    })
  }).toPass({ timeout: 15_000 })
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

/** The ticket address in the result's "Open ticket" links, in link order. */
const openedTickets = async (page: Page, pattern: RegExp) => {
  const links = detail(page).getByRole("link", { name: /^Open ticket / })
  await expect(links.first()).toBeVisible()
  const hrefs = await links.evaluateAll((els) => els.map((e) => e.getAttribute("href") ?? ""))
  return hrefs.map((h) => pattern.exec(decodeURIComponent(h))?.[0] ?? h)
}

test("234. Judge journey: ready, Backlog and restart", async ({ page, start }) => {
  const fixture = await start("judge", {
    shape: "run",
    config: { "execution-queue.max-judges": "8" },
    reloads: 1,
  })
  await openFollowUps(page)
  const readyAddr = /demo:ready-follow-ups\/\d+/

  // Ready: one ticket that passes validation, with the judged commit in its Follow-ups section.
  const golf = await file(fixture, "demo", "golf", "ready estimate=6000")
  await openResult(page, "golf")
  await expect(detail(page)).toContainText("decided by agent")
  const [ticket] = await openedTickets(page, readyAddr)
  expect(ticket).toMatch(readyAddr)
  const shown = await fixture.cli("tickets", "show", ticket)
  for (const h of [
    "## What to build",
    "## Test seams",
    "## Where to look",
    "## Acceptance criteria",
  ])
    expect(shown).toContain(h)
  expect(shown).toMatch(/Judged commit: [0-9a-f]{7,}/)
  await fixture.cli("tickets", "validate", ticket)
  expect(await fixture.cli("tickets", "show", golf)).toMatch(/Judged commit: [0-9a-f]{7,}/)

  // Large: two parts under the size limit, chained.
  await file(fixture, "demo", "hotel", "ready estimate=70000 parts=2")
  await openResult(page, "hotel")
  // The result links the first part. The second has the next number and is blocked by it.
  const [first] = await openedTickets(page, readyAddr)
  const second = first.replace(/\d+$/, (n) => String(Number(n) + 1).padStart(n.length, "0"))
  const part2 = await fixture.cli("tickets", "show", second)
  expect(part2).toContain("(part 2)")
  expect(part2).toMatch(new RegExp(`blocked_by:.*${/\d+$/.exec(first)![0]}`))

  // Design: a backlog result puts the ticket in "In a backlog".
  await file(fixture, "demo", "india", "backlog grilling")
  await openResult(page, "india")
  await expect(detail(page)).toContainText("In a backlog")
  expect(await fixture.cli("tickets", "show", "demo:ideas/02")).toContain("grilling")

  // Two design results in one project give one default Backlog.
  await file(fixture, "side", "juliet", "backlog research")
  await file(fixture, "side", "kilo", "backlog grilling")
  const sideBacklogs = async () => {
    const all = JSON.parse(await fixture.cli("server", "backlog", "--json")) as {
      projects: Array<{
        project: string
        epics: Array<{ address: string; name: string; open: number }>
      }>
    }
    return all.projects.filter((p) => p.project === "side").flatMap((p) => p.epics)
  }
  await expect
    .poll(sideBacklogs, { timeout: 30_000 })
    .toEqual([{ address: "side:backlog", name: "backlog", open: 2 }])

  // A plain folder has no commit to judge.
  await file(fixture, "notes", "lima", "ready")
  const limaTicket = () =>
    fixture.cli("tickets", "show", "notes:ready-follow-ups/02").catch(() => "")
  await expect.poll(limaTicket, { timeout: 30_000 }).toContain("## What to build")
  expect(await limaTicket()).not.toContain("Judged commit")

  // Restart: the judge list survives, and a held judge is not duplicated.
  await fixture.serverCtl("kill")
  const mike = await file(fixture, "demo", "mike", "close fixed")
  await fixture.serverCtl("start")
  const up = () =>
    fixture
      .cli("server", "status", "--json")
      .then((s) => JSON.parse(s).running)
      .catch(() => false)
  await expect.poll(up, { timeout: 30_000 }).toBe(true)
  await expect
    .poll(
      async () => (await judges(fixture).catch(() => [])).filter((t) => t.includes("Mike")).length,
      {
        timeout: 30_000,
      },
    )
    .toBe(1)
  // Follow-up numbers are sequential, so the next one is known before it is filed.
  const next = Number(/\d+$/.exec(mike)![0]) + 1
  await writeFile(fixture.judgeHook, `demo:follow-ups/${next} hold\n`)
  const november = await file(fixture, "demo", "november", "close fixed")
  expect(november).toBe(`demo:follow-ups/${next}`)
  await expect
    .poll(async () => (await judges(fixture)).filter((t) => t.includes("November")).length)
    .toBe(1)
  await fixture.serverCtl("kill")
  await fixture.serverCtl("start")
  await expect.poll(up, { timeout: 30_000 }).toBe(true)
  await expect
    .poll(async () => (await judges(fixture)).filter((t) => t.includes("November")).length)
    .toBe(1)
  await fixture.release()
  await page.reload()
  await openResult(page, "november")
  await expect(detail(page)).toContainText("Closed as fixed")
})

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
