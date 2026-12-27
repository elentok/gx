import { expect, test } from "./fixture"
import type { Fixture } from "./fixture"
import type { Page } from "@playwright/test"
import { stat, writeFile } from "node:fs/promises"
import { dirname, join } from "node:path"
import { detail, file, judges, openFollowUps, results } from "./judgeHelpers"
import { goto } from "./sidebarKit"

// Server round trips, SSE, the fake judge and restarts, which vitest and Go tests cannot see together.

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

/** When the Judge of `tag` last wrote its record file, or 0 while it has not started. */
const recordedAt = async (fixture: Fixture, tag: string) => {
  const list = JSON.parse(await fixture.cli("server", "one-offs", "--type", "judge", "--json")) as {
    one_offs: Array<{ address: string; title: string }>
  }
  const addresses = list.one_offs.filter((o) => o.title.toLowerCase().includes(tag))
  expect(addresses).toHaveLength(1)
  const name = `${addresses[0].address.replace(/[^A-Za-z0-9_-]/g, "_")}.jsonl`
  return stat(join(dirname(fixture.judgeHook), "judge-records", name)).then(
    (s) => s.mtimeMs,
    () => 0,
  )
}

/** Files a follow-up and waits until its Judge is listed, so the Judges are as old as the filing order. */
const fileListed = async (fixture: Fixture, project: string, tag: string) => {
  const address = await file(fixture, project, tag, "close fixed")
  await expect
    .poll(async () => (await judges(fixture)).filter((t) => t.toLowerCase().includes(tag)).length)
    .toBe(1)
  return address
}

/** A `run` fixture with one Judge slot, and a pace that holds none of the Judges. */
const oneSlot = {
  shape: "run",
  config: {
    "execution-queue.max-judges": "1",
    "execution-queue.judge-starts-per-hour": "100",
  },
}

/**
 * Proves on a fixture with one Judge slot that an urgent follow-up's Judge starts first. With
 * `removed`, the mark is taken off while the Judges wait.
 */
const urgentStartOrder = async (fixture: Fixture, removed: boolean) => {
  // The hook must name the filler before it is filed. An archived follow-up takes a number too, so
  // it names the few numbers after an earlier one. The release frees every held Judge.
  const warm = await fileListed(fixture, "demo", "warm")
  const hooks = [1, 2, 3, 4].map((i) => warm.replace(/\d+$/, (n) => `${Number(n) + i} hold`))
  await writeFile(fixture.judgeHook, hooks.join("\n"))
  await fileListed(fixture, "demo", "filler")
  await expect.poll(() => recordedAt(fixture, "filler")).toBeGreaterThan(0)

  const alpha = await fileListed(fixture, "demo", "alpha")
  const bravo = await fileListed(fixture, "side", "bravo")
  const charlie = await fileListed(fixture, "demo", "charlie")
  await fixture.cli("tickets", "follow-up", "urgent", charlie, "--reason", "it blocks work")
  if (removed) await fixture.cli("tickets", "follow-up", "not-urgent", charlie)
  const order = removed ? ["alpha", "bravo", "charlie"] : ["charlie", "alpha", "bravo"]
  for (const tag of order) expect(await recordedAt(fixture, tag)).toBe(0)

  await fixture.release()
  for (const address of [alpha, bravo, charlie])
    await expect
      .poll(() => fixture.cli("tickets", "show", address), { timeout: 30_000 })
      .toContain("reason: fixed")
  // With one slot the Judges run one after the other, so finish order is start order.
  const [first, second, third] = await Promise.all(order.map((tag) => recordedAt(fixture, tag)))
  expect(first).toBeGreaterThan(0)
  expect(second, order.join()).toBeGreaterThan(first)
  expect(third, order.join()).toBeGreaterThan(second)
}

test("234. Judge journey: ready, Backlog and restart", async ({ page, start }) => {
  const fixture = await start("judge", {
    shape: "run",
    config: {
      "execution-queue.max-judges": "8",
      "execution-queue.judge-starts-per-hour": "100",
    },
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

  // A mark removed before the next claim no longer counts.
  await urgentStartOrder(await start("judge", oneSlot), true)
})

test("234. Judge journey: closes", async ({ page, start }) => {
  const fixture = await start("judge", {
    shape: "run",
    config: { "execution-queue.max-judges": "8" },
  })
  await openFollowUps(page)

  // A filed follow-up gets a judge with no reload, and it lists one judge per follow-up.
  const alpha = await file(fixture, "demo", "alpha", "close fixed")
  await expect(results(page).getByRole("button")).toHaveCount(1)
  await openResult(page, "alpha")
  await expect(detail(page)).toContainText("Closed as fixed")
  await expect(detail(page)).toContainText("The fake judge checked the code.")
  const titles = await judges(fixture)
  expect(titles.filter((t) => t.includes("Alpha"))).toHaveLength(1)
  // The seeded asking follow-up's judge is the other one.
  expect(titles).toHaveLength(2)

  await file(fixture, "demo", "bravo", "close obsolete")
  const charlie = await file(fixture, "demo", "charlie", "close duplicate follow-up")
  for (const [tag, directive] of [
    ["delta", "close duplicate unbuilt"],
    ["echo", "close duplicate backlog"],
  ])
    await file(fixture, "demo", tag, directive)
  await expect(results(page).getByRole("button")).toHaveCount(5, { timeout: 30_000 })
  await openResult(page, "bravo")
  await expect(detail(page)).toContainText("Closed as obsolete")
  for (const tag of ["charlie", "delta", "echo"]) {
    await openResult(page, tag)
    await expect(detail(page)).toContainText("Closed as duplicate")
  }

  // The "seen again" note is on the older follow-up, the unbuilt ticket and the Backlog ticket.
  for (const kept of ["demo:follow-ups/1001", "demo:fixes/01", "demo:ideas/01"])
    expect(await fixture.cli("tickets", "show", kept)).toMatch(/Seen again in demo:follow-ups\/\d+/)
  // The archived follow-ups keep the close reason.
  expect(await fixture.cli("tickets", "show", alpha)).toContain("reason: fixed")
  expect(await fixture.cli("tickets", "show", charlie)).toContain("reason: duplicate")

  // The pace holds the second Judge until the limit goes up. A fresh server has no earlier starts.
  const paced = await start("judge", {
    shape: "run",
    config: { "execution-queue.judge-starts-per-hour": "1" },
  })
  await openFollowUps(page)
  await file(paced, "demo", "foxtrot", "close fixed")
  await expect(results(page).getByRole("button")).toHaveCount(1)
  // Filed after the first result, so the order is certain.
  await file(paced, "demo", "golf", "close fixed")
  const held = page.getByRole("region", { name: "Waiting" }).getByRole("button", { name: /golf/i })
  await expect(held).toContainText(/demo · waits for the hourly limit · next start .*\d\d:\d\d/)
  await expect(held).not.toContainText(/filed /)
  await held.click()
  await expect(detail(page)).toContainText(/Waits for the hourly limit · next start .*\d\d:\d\d/)

  await goto(page, "#/settings/s/execution-queue")
  await page.getByRole("textbox", { name: "Judge starts per hour", exact: true }).fill("2")
  const save = page.getByRole("button", { name: "Save", exact: true }).and(page.locator(":enabled"))
  await save.click()
  await expect(save).toHaveCount(0)

  await goto(page, "#/follow-ups")
  await expect(results(page).getByRole("button")).toHaveCount(2, { timeout: 30_000 })
  await expect(results(page).getByRole("button", { name: /^golf export/i })).toBeVisible()

  // An urgent follow-up's Judge starts first.
  await urgentStartOrder(await start("judge", oneSlot), false)
})
