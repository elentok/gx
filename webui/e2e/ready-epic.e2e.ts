import { expect, test } from "./fixture"
import type { Fixture } from "./fixture"
import { readFile } from "node:fs/promises"
import { file } from "./judgeHelpers"

// Server round trips, the fake judge and the queue, which Go tests of the batch rule cannot see
// together. The rule itself is in tickets/readybatch.

// The seeded median of claude's judged tickets in shape `batch` (`judge_ratios`).
const claudeMedian = 2
const readyAddr = /demo:ready-follow-ups(?:-2)?\/\d+/g

/** Files a ready follow-up and returns its address and the Ready ticket it landed in. */
const place = async (fixture: Fixture, tag: string, files: string) => {
  const followUp = await file(fixture, "demo", tag, `ready files=${files} estimate=2000`)
  const found = async () => {
    for (const epic of ["ready-follow-ups", "ready-follow-ups-2"]) {
      const brief = await fixture.cli("tickets", "show", `demo:${epic}`, "--brief").catch(() => "")
      for (const m of brief.matchAll(readyAddr)) {
        const shown = await fixture.cli("tickets", "show", m[0]).catch(() => "")
        if (shown.includes(`From ${followUp}`)) return m[0]
      }
    }
    return ""
  }
  await expect.poll(found, { timeout: 30_000 }).not.toBe("")
  return { followUp, ticket: await found() }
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
    config: { "execution-queue.max-judges": "8" },
  })
  const set = (...args: string[]) => fixture.cli("server", "settings-set", ...args)

  // Four related follow-ups share one ticket, the fifth gets its own and waits for the first.
  const filed: string[] = []
  for (const tag of ["alpha", "bravo", "charlie", "delta", "echo"])
    filed.push((await place(fixture, tag, "src/a.go")).followUp)
  const listed = await brief(fixture, "ready-follow-ups")
  expect(listed).toContain("Code review: ready-follow-ups")
  expect(listed.match(/ implement /g)).toHaveLength(2)
  expect(listed).toContain("Fix the follow-up and 3 more")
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
  await fixture.cli("server", "queue", "add", "demo:ready-follow-ups/04")
  const yankee = await place(fixture, "yankee", "src/y.go")
  expect(yankee.ticket).toBe("demo:ready-follow-ups-2/02")
  expect(await blockerNames(fixture, "ready-follow-ups-2")).toEqual([])
  // Removed from the queue again, the ticket takes nothing new.
  await fixture.cli("server", "queue", "remove", "demo:ready-follow-ups/04")
  const zulu2 = await place(fixture, "zulu two", "src/z2.go")
  expect(zulu2.ticket).toBe("demo:ready-follow-ups-2/02")
  expect(await fixture.cli("tickets", "show", "demo:ready-follow-ups/04")).not.toContain(
    zulu2.followUp,
  )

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
