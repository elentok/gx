import { expect, landed, test } from "./fixture"
import type { Fixture } from "./fixture"
import type { Locator, Page } from "@playwright/test"
import { readFile } from "node:fs/promises"
import { file } from "./judgeHelpers"

// Server round trips, the fake judge and the queue, which Go tests of the batch rule cannot see
// together. The rule itself is in tickets/readybatch.

// The seeded median of claude's judged tickets in shape `batch` (`judge_ratios`).
const claudeMedian = 2
const readyAddr = /(?:demo|side):ready-follow-ups(?:-2)?\/\d+/g

/** Files a ready follow-up and returns its address and the Ready ticket it landed in. */
const place = async (
  fixture: Fixture,
  tag: string,
  files: string,
  opts: { project?: string; extra?: string } = {},
) => {
  const project = opts.project ?? "demo"
  const followUp = await file(
    fixture,
    project,
    tag,
    `ready files=${files} estimate=2000${opts.extra ?? ""}`,
  )
  const found = async () => {
    for (const epic of ["ready-follow-ups", "ready-follow-ups-2"]) {
      const brief = await fixture
        .cli("tickets", "show", `${project}:${epic}`, "--brief")
        .catch(() => "")
      for (const m of brief.matchAll(readyAddr)) {
        const shown = await fixture.cli("tickets", "show", m[0]).catch(() => "")
        if (shown.includes(`From ${followUp}`)) return m[0]
      }
    }
    return ""
  }
  await expect.poll(found, { timeout: 30_000 }).not.toBe("")
  // The ticket is published before its follow-up is archived, and Close needs that. The original
  // address then names the Ready ticket and the archived follow-up, in a note or, when a split
  // gave it two tickets, in the ambiguity error.
  const shownOriginal = () => fixture.cli("tickets", "show", followUp).catch((e) => String(e))
  await expect.poll(shownOriginal, { timeout: 30_000 }).toMatch(/follow-ups-archived\/\d+/)
  const archived = /\S*follow-ups-archived\/\d+/.exec(await shownOriginal())![0]
  return { followUp, ticket: await found(), archived }
}

const brief = (fixture: Fixture, epic: string) =>
  fixture.cli("tickets", "show", `demo:${epic}`, "--brief")

/** The frontmatter of a ticket, read from the file the `path:` line names. */
const frontmatter = async (fixture: Fixture, ticket: string) => {
  const shown = await fixture.cli("tickets", "show", ticket)
  return readFile(/^path: (.*)$/m.exec(shown)![1], "utf8")
}

const epicDetail = async (fixture: Fixture, epic: string) =>
  JSON.parse(await fixture.cli("server", "epics", "detail", `demo:${epic}`, "--json")) as {
    blockers?: Array<{ name: string }>
    state: string
  }

const blockerNames = async (fixture: Fixture, epic: string) =>
  ((await epicDetail(fixture, epic)).blockers ?? []).map((b) => b.name)

test("236. Ready epic: batching and waiting", async ({ start }) => {
  const fixture = await start("judge", {
    shape: "batch",
    hold: true,
    config: {
      "execution-queue.max-judges": "8",
      "execution-queue.judge-starts-per-hour": "100",
    },
  })
  const set = (...args: string[]) => fixture.cli("server", "settings-set", ...args)

  // Four related follow-ups share one ticket, the fifth gets its own and waits for the first.
  const filed: string[] = []
  for (const tag of ["alpha", "bravo", "charlie", "delta", "echo"])
    filed.push((await place(fixture, tag, "src/a.go")).followUp)
  const listed = await brief(fixture, "ready-follow-ups")
  expect(listed).toContain("Code review: ready-follow-ups")
  expect(listed.match(/ implement /g)).toHaveLength(2)
  expect(listed).toContain("Alpha export misbehaves judge ready files src a go and 3 more")
  const batch = await fixture.cli("tickets", "show", "demo:ready-follow-ups/02")
  for (const f of filed.slice(0, 4)) expect(batch).toContain(`### From ${f}`)
  expect(batch).not.toContain(filed[4])
  const head = await frontmatter(fixture, "demo:ready-follow-ups/02")
  for (const f of filed.slice(0, 4)) expect(head).toContain(f)
  expect(head).toMatch(/plain_estimate: 8000/)
  expect(head).toMatch(new RegExp(`expected_context_window: ${8000 * claudeMedian}`))
  expect(head).toMatch(/judge_harness: claude/)

  // The fifth shows its blocker and names the older fix.
  const fifth = await fixture.cli("tickets", "show", "demo:ready-follow-ups/03")
  expect(fifth).toMatch(/^blocked_by: 02$/m)
  expect(fifth).toContain("## Older fix")
  expect(fifth).toContain("`demo:ready-follow-ups/02`")

  // A full batch: a lower follow-up limit changes the next grouping. A shared folder alone shows no
  // blocker, a shared file does.
  await set("--set", "fix-batch.max-follow-ups=1")
  expect((await place(fixture, "zulu", "src/z.go")).ticket).toBe("demo:ready-follow-ups/04")
  expect(await fixture.cli("tickets", "show", "demo:ready-follow-ups/04")).not.toContain(
    "blocked_by",
  )
  const limited = await place(fixture, "limit", "src/a.go")
  expect(limited.ticket).toBe("demo:ready-follow-ups/05")
  expect(await fixture.cli("tickets", "show", limited.ticket)).toMatch(/^blocked_by: 02, 03$/m)
  await set("--remove", "fix-batch.max-follow-ups")

  // A lower work limit does too: ticket 03 holds one window, so a second one no longer fits.
  await set("--set", `fix-batch.max-work-tokens=${2000 * claudeMedian}`)
  expect((await place(fixture, "work", "src/a.go")).ticket).toBe("demo:ready-follow-ups/06")
  await set("--remove", "fix-batch.max-work-tokens")

  // One queued ticket closes the epic to joins: the next ready follow-up opens the next epic.
  // Ticket 05 is blocked, so it never goes live and can be removed again.
  await fixture.cli("server", "queue", "add", "demo:ready-follow-ups/05")
  const yankee = await place(fixture, "yankee", "src/y.go")
  expect(yankee.ticket).toBe("demo:ready-follow-ups-2/02")
  // The server learns of a new epic after the CLI can already read its tickets.
  await expect(async () =>
    expect(await blockerNames(fixture, "ready-follow-ups-2")).toEqual([]),
  ).toPass({ timeout: 10_000 })
  // Removed from the queue again, the older epic still takes nothing new.
  await fixture.cli("server", "queue", "remove", "demo:ready-follow-ups/05")
  const zulu2 = await place(fixture, "zulu two", "src/z2.go")
  expect(zulu2.ticket).toBe("demo:ready-follow-ups-2/02")
  expect(await holding(fixture, "ready-follow-ups", zulu2.followUp)).toEqual([])

  // The whole older epic queued: a follow-up that shares a file with it makes the newer epic wait.
  await fixture.cli("server", "queue", "add", "demo:ready-follow-ups")
  const waits = await place(fixture, "waits", "src/a.go")
  expect(waits.ticket).toBe("demo:ready-follow-ups-2/02")
  await expect.poll(() => blockerNames(fixture, "ready-follow-ups-2")).toEqual(["ready-follow-ups"])
  expect((await epicDetail(fixture, "ready-follow-ups-2")).state).toBe("waiting-on-epic")

  // The new tickets validate, and none is blocked by a ticket of another epic.
  for (const epic of ["ready-follow-ups", "ready-follow-ups-2"]) {
    for (const m of (await brief(fixture, epic)).matchAll(readyAddr)) {
      await fixture.cli("tickets", "validate", m[0])
      const blockedBy = /^blocked_by: (.*)$/m.exec(await fixture.cli("tickets", "show", m[0]))
      expect(blockedBy?.[1] ?? "").not.toContain(":")
    }
  }
})

/** The follow-up's line on the epic page. */
const line = (page: Page, followUp: string) => page.locator(`li[data-follow-up="${followUp}"]`)

/** Presses Close or Move to a backlog on a follow-up's line; a phone has them in a menu. */
const act = async (page: Page, followUp: string, action: "Close" | "Move to a backlog") => {
  // A split follow-up has a line under each of its tickets, and either one acts on the whole.
  const li = line(page, followUp).first()
  if (page.viewportSize()!.width < 600) {
    await li.getByRole("button", { name: "More actions" }).click()
    await page.getByRole("menuitem", { name: action, exact: true }).click()
  } else {
    await li.getByRole("button", { name: action, exact: true }).click()
  }
}

const closeWith = async (page: Page, followUp: string, reason: string, note = "") => {
  await act(page, followUp, "Close")
  const dialog = page.getByRole("dialog", { name: "Close follow-up" })
  await dialog.getByRole("radio", { name: reason }).click()
  if (note) await dialog.getByPlaceholder("Note (optional)").fill(note)
  return dialog
}

const sendClose = async (dialog: Locator) => {
  await dialog.getByRole("button", { name: "Close follow-up" }).click()
  await expect(dialog).toHaveCount(0)
}

const moveTo = async (page: Page, followUp: string, note: string) => {
  await act(page, followUp, "Move to a backlog")
  const dialog = page.getByRole("dialog", { name: "Move to a backlog" })
  await expect(dialog.getByRole("radio")).toHaveCount(1)
  await dialog.getByPlaceholder("Note (optional)").fill(note)
  await dialog.getByRole("button", { name: "Move", exact: true }).click()
  await expect(dialog).toHaveCount(0)
}

const epicPage = async (page: Page, epic: string) => {
  await page.evaluate((h) => (window.location.hash = h), `#/e/${epic}`)
  await landed(page, new RegExp(`/e/${epic}$`), epic.split(":")[1])
}

/** The tickets of an epic that hold a `From <followUp>` section. */
const holding = async (fixture: Fixture, epic: string, followUp: string) => {
  const found: string[] = []
  for (const m of (await brief(fixture, epic).catch(() => "")).matchAll(readyAddr)) {
    const shown = await fixture.cli("tickets", "show", m[0]).catch(() => "")
    if (shown.includes(`From ${followUp}`)) found.push(m[0])
  }
  return found
}

/** Close and Move on one layout: the desktop buttons and the phone menu share every step. */
const closeAndMove = async (page: Page, fixture: Fixture) => {
  const set = (...args: string[]) => fixture.cli("server", "queue", ...args)
  const shown = (address: string) => () => fixture.cli("tickets", "show", address)

  // The older epic is queued, so a follow-up that shares its file makes the newer epic wait.
  const older = await place(fixture, "older", "src/a.go")
  await set("add", "demo:ready-follow-ups")
  const waits = await place(fixture, "waits", "src/a.go")
  expect(waits.ticket).toBe("demo:ready-follow-ups-2/02")
  await expect.poll(() => blockerNames(fixture, "ready-follow-ups-2")).toEqual(["ready-follow-ups"])
  const others = await Promise.all(
    ["fixed", "obsolete", "worthless", "dup", "moved", "split"].map((tag, i) =>
      place(fixture, tag, `dir${i}/x.go`, tag === "split" ? { extra: " parts=2" } : {}),
    ),
  )
  const [fixed, obsolete, worthless, dup, moved, split] = others

  // Closing the follow-up that made the epic wait removes the blocker.
  await epicPage(page, "demo:ready-follow-ups-2")
  await sendClose(await closeWith(page, waits.followUp, "Already fixed", "done elsewhere"))
  await expect(line(page, waits.followUp)).toHaveCount(0)
  await expect.poll(() => blockerNames(fixture, "ready-follow-ups-2")).toEqual([])
  await expect.poll(shown(waits.archived)).toContain("fixed")
  expect(await holding(fixture, "ready-follow-ups-2", waits.followUp)).toEqual([])

  // Each reason lands on the original follow-up, and an emptied ticket leaves the epic.
  await sendClose(await closeWith(page, obsolete.followUp, "Obsolete"))
  await expect.poll(shown(obsolete.archived)).toContain("obsolete")
  await sendClose(await closeWith(page, worthless.followUp, "Not worth it"))
  await expect.poll(shown(worthless.archived)).toContain("not-worth-it")
  for (const f of [obsolete, worthless])
    expect(await holding(fixture, "ready-follow-ups-2", f.followUp)).toEqual([])

  // Duplicate cannot be sent until a kept ticket is picked.
  const dialog = await closeWith(page, dup.followUp, "Duplicate")
  await expect(dialog.getByRole("button", { name: "Close follow-up" })).toBeDisabled()
  await dialog.getByRole("searchbox", { name: "Search tickets" }).fill("Quote names")
  await dialog.getByTestId("kept-picker").getByRole("button").first().click()
  await sendClose(dialog)
  await expect.poll(shown(dup.archived)).toMatch(/^- reason: duplicate\n- note: demo:fixes\/01$/m)

  // Move with a note creates an open grilling ticket in the Backlog.
  await moveTo(page, moved.followUp, "decide the export shape")
  await expect.poll(shown(moved.followUp)).toContain("decide the export shape")
  const inBacklog = await shown(moved.followUp)()
  expect(inBacklog).toMatch(/^demo:ideas\/\d+ /m)
  expect(inBacklog).toMatch(/^type: grilling$/m)
  expect(inBacklog).toMatch(/^status: open$/m)
  await expect(line(page, moved.followUp)).toHaveCount(0)

  // A split follow-up closes in all its unbuilt tickets.
  expect((await holding(fixture, "ready-follow-ups-2", split.followUp)).length).toBe(2)
  await sendClose(await closeWith(page, split.followUp, "Not worth it"))
  await expect.poll(() => holding(fixture, "ready-follow-ups-2", split.followUp)).toEqual([])

  // Fixed stays: its line still shows, so the epic is not empty.
  await expect(line(page, fixed.followUp)).toBeVisible()

  // A project with no Backlog offers the default one, and the emptied epic leaves with its review ticket.
  const side = await place(fixture, "side", "src/s.go", { project: "side" })
  await epicPage(page, "side:ready-follow-ups")
  await moveTo(page, side.followUp, "later")
  await expect(page).toHaveURL(/\/epics$/)
  await expect
    .poll(() =>
      fixture.cli("tickets", "show", "side:ready-follow-ups", "--brief").then(
        () => "there",
        () => "gone",
      ),
    )
    .toBe("gone")
  await expect.poll(shown(side.followUp)).toContain("later")

  // A queued epic has no buttons.
  await epicPage(page, "demo:ready-follow-ups")
  await expect(line(page, older.followUp)).toBeVisible()
  await expect(line(page, older.followUp).getByRole("button")).toHaveCount(0)

  // A repeat of an unbuilt problem adds a note to its ticket and files no new follow-up.
  const headings = async () => (await shown("demo:fixes/01")()).match(/^## .*$/gm)
  const before = await headings()
  const again = await file(fixture, "demo", "again", "close duplicate unbuilt")
  await expect.poll(shown("demo:fixes/01")).toContain(`Seen again in ${again}`)
  expect(await headings()).toEqual(before)
  await expect.poll(shown(again)).toContain("duplicate")
}

test("237. Ready epic: Close and Move", async ({ page, start }) => {
  const fixture = await start("judge", {
    shape: "batch",
    hold: true,
    config: {
      "execution-queue.max-judges": "8",
      "execution-queue.judge-starts-per-hour": "100",
    },
  })
  await closeAndMove(page, fixture)
})

test("238. Ready epic: Close and Move on a phone", async ({ page, start }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  const fixture = await start("judge", {
    shape: "batch",
    hold: true,
    config: {
      "execution-queue.max-judges": "8",
      "execution-queue.judge-starts-per-hour": "100",
    },
  })
  await closeAndMove(page, fixture)
})
