import { expect, test } from "./fixture"
import type { Fixture } from "./fixture"
import type { Page } from "@playwright/test"
import { execFile } from "node:child_process"
import { mkdir, readFile, writeFile } from "node:fs/promises"
import { dirname, join } from "node:path"
import { promisify } from "node:util"
import { detail, file, judges, openFollowUps, results } from "./judgeHelpers"

// Server round trips, SSE, the grouped notice and the fake judge, which vitest and Go tests cannot
// see together. The answer, close and failure rules themselves are in the server's Go tests.
const git = promisify(execFile)

const row = (page: Page, tag: string) =>
  page.getByRole("button", { name: new RegExp(`^${tag} export`, "i") })

/** Files a follow-up whose judge asks, and opens its card. */
const ask = async (page: Page, fixture: Fixture, tag: string, keys = "") => {
  await file(fixture, "demo", tag, `ready-question${keys}`)
  await row(page, tag).click()
  await expect(detail(page)).toContainText("Which of these should it do?")
}

const send = async (page: Page, choice: string, note = "") => {
  await detail(page).getByRole("button", { name: choice, exact: true }).click()
  if (note) {
    await detail(page).getByRole("button", { name: "Note on question 1" }).click()
    await detail(page).getByPlaceholder("Note on this question").fill(note)
  }
  await detail(page).getByRole("button", { name: "Send answer" }).click()
}

const judgeCount = async (fixture: Fixture, tag: string) =>
  (await judges(fixture)).filter((t) => t.toLowerCase().includes(tag)).length

// Both chat transports post once each, so one notice is two posts.
const askPosts = async (fixture: Fixture) =>
  (await fixture.chatPosts()).filter((p) => p.includes("A Judge asks")).length

/** How often the fake judge of the follow-up tagged `tag` was launched: each launch records one `initialize`. */
const launches = async (fixture: Fixture, tag: string) => {
  const list = JSON.parse(await fixture.cli("server", "one-offs", "--type", "judge", "--json")) as {
    one_offs: Array<{ address: string; title: string }>
  }
  const addresses = list.one_offs
    .filter((o) => o.title.toLowerCase().includes(tag))
    .map((o) => o.address)
  expect(addresses).toHaveLength(1)
  const name = `${addresses[0].replace(/[^A-Za-z0-9_-]/g, "_")}.jsonl`
  const record = await readFile(join(dirname(fixture.judgeHook), "judge-records", name), "utf8")
  return record.split("\n").filter((l) => l && JSON.parse(l).name === "initialize").length
}

test("235. Judge question and failure: questions", async ({ page, start }) => {
  const fixture = await start("judge", {
    shape: "run",
    config: {
      "execution-queue.max-judges": "8",
      "execution-queue.judge-starts-per-hour": "100",
    },
  })
  await openFollowUps(page)

  // The seeded question shows its options and recommendation. Answering it clears the latch of the
  // grouped notice, so the two questions below are the first to announce.
  await expect(detail(page)).toContainText("Which of these should it do?")
  await expect(detail(page)).toContainText("Do the small fix")
  await expect(detail(page)).toContainText("Leave it")
  await send(page, "Leave it")
  await expect(results(page).getByRole("button")).toHaveCount(1, { timeout: 30_000 })

  // Two questions waiting give one grouped notice.
  await file(fixture, "demo", "tango", "ready-question")
  await file(fixture, "demo", "uniform", "ready-question")
  await expect(row(page, "tango")).toBeVisible()
  await expect(row(page, "uniform")).toBeVisible()
  await expect.poll(() => askPosts(fixture), { timeout: 30_000 }).toBe(2)
  await expect(row(page, "tango")).toBeVisible()

  // The recommended answer publishes the draft and starts no new judge.
  await row(page, "tango").click()
  await expect(detail(page)).toContainText("Which of these should it do?")
  const before = (await judges(fixture)).length
  await send(page, "Do the small fix")
  await expect(results(page).getByRole("button", { name: /^tango export/i })).toBeVisible()
  await results(page)
    .getByRole("button", { name: /^tango export/i })
    .click()
  await expect(detail(page).getByRole("link", { name: /^Open ticket / })).toBeVisible()
  expect((await judges(fixture)).length).toBe(before)

  // Another answer starts one judge, which asks nothing and ends ready.
  await row(page, "uniform").click()
  await send(page, "Do the full change")
  await expect.poll(() => judgeCount(fixture, "uniform")).toBe(2)
  await results(page)
    .getByRole("button", { name: /^uniform export/i })
    .click()
  await expect(detail(page).getByRole("link", { name: /^Open ticket / })).toBeVisible()
  expect(await judgeCount(fixture, "uniform")).toBe(2)
  // No later notice: read after a whole judge run, so a stray post has had time to land. It must come
  // before the next question, which rightly announces again.
  expect(await askPosts(fixture)).toBe(2)

  // The recommended answer with a note counts as another answer.
  await ask(page, fixture, "victor")
  await send(page, "Do the small fix", "Keep it small")
  await expect.poll(() => judgeCount(fixture, "victor")).toBe(2)
  await expect(results(page).getByRole("button", { name: /^victor export/i })).toBeVisible()

  // A cited file that changes before the recommended answer fails the second check: a new judge.
  const repo = join(dirname(fixture.judgeHook), "demo-repo")
  const trunk = (...args: string[]) =>
    git("git", ["-c", "user.name=fixture", "-c", "user.email=fixture@example.com", ...args], {
      cwd: repo,
    })
  await mkdir(join(repo, "src"))
  await writeFile(join(repo, "src", "export.go"), "package src\n")
  await trunk("add", ".")
  await trunk("commit", "-m", "add export.go")
  await ask(page, fixture, "whiskey", " cause=`src/export.go`")
  await trunk("rm", "src/export.go")
  await trunk("commit", "-m", "drop export.go")
  await send(page, "Do the small fix")
  await expect.poll(() => judgeCount(fixture, "whiskey")).toBe(2)
})

const gone = async (page: Page, tag: string) => {
  await expect(row(page, tag)).toHaveCount(0)
}

/** Opens the ticket page of a follow-up from its card. */
const openPage = async (page: Page, tag: string) => {
  await row(page, tag).click()
  await detail(page).getByRole("link", { name: "Open follow-up" }).click()
  await expect(page.getByRole("button", { name: "Close", exact: true })).toBeVisible()
}

/** Closes the open ticket page's follow-up as "Not worth it" and returns to the list. */
const closeFromPage = async (page: Page) => {
  await page.getByRole("button", { name: "Close", exact: true }).click()
  const dialog = page.getByRole("dialog", { name: "Close follow-up" })
  await dialog.getByRole("button", { name: "Close follow-up" }).click()
  await expect(dialog).toHaveCount(0)
  await backToList(page)
}

// The sidebar button reads "Follow-ups · n open" while any is open, so the way back is the page's history.
const backToList = async (page: Page) => {
  await page.goBack()
  await expect(page.getByRole("heading", { name: "Follow-ups", level: 1 })).toBeVisible()
}

// `tickets set` leaves claiming to the server, so a person's claim is the file's status line.
const setStatus = async (fixture: Fixture, address: string, status: string) => {
  const path = /^path: (.+)$/m.exec(await fixture.cli("tickets", "show", address))![1]
  await writeFile(
    path,
    (await readFile(path, "utf8")).replace(/^status: .*$/m, `status: ${status}`),
  )
}

const hook = (fixture: Fixture, lines: string[]) =>
  writeFile(fixture.judgeHook, `${lines.join("\n")}\n`)

test("235. Judge question and failure: failures and person actions", async ({ page, start }) => {
  const fixture = await start("judge", {
    shape: "run",
    config: {
      "execution-queue.max-judges": "8",
      "execution-queue.judge-starts-per-hour": "100",
    },
  })
  await openFollowUps(page)
  // Follow-up numbers are sequential, so hooks name the follow-ups before they are filed.
  const base = await file(fixture, "demo", "alpha", "ready")
  const at = (n: number) => `demo:follow-ups/${Number(/\d+$/.exec(base)![0]) + n}`
  // bravo, kilo (the kept ticket), charlie and the claimed one hold; delta fails; the cancelled one holds.
  const holds = [1, 2, 3, 5, 6].map((n) => `${at(n)} hold`)
  await hook(fixture, [...holds, `${at(4)} fail`, `${at(7)} fail`])
  await expect(results(page).getByRole("button", { name: /^alpha export/i })).toBeVisible({
    timeout: 30_000,
  })
  // Ready and Backlog results are final.
  await results(page)
    .getByRole("button", { name: /^alpha export/i })
    .click()
  await expect(detail(page).getByRole("link", { name: /^Open ticket / })).toBeVisible()
  await expect(detail(page).getByRole("button", { name: "Reopen" })).toHaveCount(0)

  // Close while a judge works leaves no row and no result.
  expect(await file(fixture, "demo", "bravo", "close fixed")).toBe(at(1))
  await expect(row(page, "bravo")).toBeVisible()
  await openPage(page, "bravo")
  await closeFromPage(page)
  await gone(page, "bravo")
  await expect.poll(() => fixture.cli("tickets", "show", at(1))).toContain("cancelled")

  // Duplicate cannot be sent before a kept ticket is picked.
  const kept = await file(fixture, "demo", "kilo", "close fixed")
  expect(kept).toBe(at(2))
  expect(await file(fixture, "demo", "charlie", "close fixed")).toBe(at(3))
  await expect(row(page, "charlie")).toBeVisible()
  await openPage(page, "charlie")
  await page.getByRole("button", { name: "Close", exact: true }).click()
  const dialog = page.getByRole("dialog", { name: "Close follow-up" })
  await dialog.getByRole("radio", { name: "Duplicate" }).click()
  await expect(dialog.getByRole("button", { name: "Close follow-up" })).toBeDisabled()
  await dialog.getByRole("searchbox", { name: "Search tickets" }).fill("kilo")
  await expect(dialog.getByTestId("kept-picker").getByRole("button").first()).toHaveCSS(
    "align-items",
    "center",
  )
  await dialog.getByTestId("kept-picker").getByRole("button").first().click()
  await dialog.getByRole("button", { name: "Close follow-up" }).click()
  await expect(dialog).toHaveCount(0)
  await backToList(page)
  await gone(page, "charlie")
  const shown = await fixture.cli("tickets", "show", at(3))
  expect(shown).toContain("cancelled")
  expect(shown).toMatch(new RegExp(`^- reason: duplicate\\n- note: ${kept}$`, "m"))

  // A failed follow-up closes too.
  expect(await file(fixture, "demo", "delta", "close fixed")).toBe(at(4))
  await row(page, "delta").click()
  await expect(detail(page).getByRole("button", { name: "Retry" })).toBeVisible({ timeout: 30_000 })
  await openPage(page, "delta")
  await closeFromPage(page)
  await gone(page, "delta")

  // Claiming a judging follow-up ends its judge; releasing it starts another, and no Retry shows.
  expect(await file(fixture, "demo", "echo", "close fixed")).toBe(at(5))
  await expect.poll(() => judgeCount(fixture, "echo")).toBe(1)
  await setStatus(fixture, at(5), "claimed")
  await expect(row(page, "echo")).toHaveCount(0)
  // The old judge ends before the release, so the release starts the second one.
  await expect
    .poll(async () => {
      const list = JSON.parse(await fixture.cli("server", "one-offs", "--type", "judge", "--json"))
      return list.one_offs
        .filter((o: { title: string }) => o.title.toLowerCase().includes("echo"))
        .map((o: { status: string }) => o.status)
    })
    .toEqual(["cancelled"])
  await setStatus(fixture, at(5), "open")
  await expect.poll(() => judgeCount(fixture, "echo")).toBe(2)
  await row(page, "echo").click()
  await expect(detail(page)).toContainText("Open the judge")
  await expect(detail(page).getByRole("button", { name: "Retry" })).toHaveCount(0)

  // Cancelling a judge from its page leaves a failed follow-up with Retry.
  expect(await file(fixture, "demo", "golf", "close fixed")).toBe(at(6))
  await row(page, "golf").click()
  await detail(page).getByRole("link", { name: "Open the judge" }).click()
  await page
    .getByTestId("page-header-actions")
    .getByRole("button", { name: "More actions" })
    .click()
  await page.getByRole("menuitem", { name: "Cancel run" }).click()
  const cancel = page.getByRole("alertdialog", { name: /^Cancel run of / })
  await cancel.getByRole("button", { name: /^Cancel run/ }).click()
  await expect(cancel).toHaveCount(0)
  await backToList(page)
  await row(page, "golf").click()
  await expect(detail(page).getByRole("button", { name: "Retry" })).toBeVisible()

  // A hooked failure shows its reason and Retry. With the hook gone, Retry saves a result.
  expect(await file(fixture, "demo", "hotel", "close obsolete")).toBe(at(7))
  await row(page, "hotel").click()
  await expect(detail(page).getByRole("button", { name: "Retry" })).toBeVisible({ timeout: 30_000 })
  await expect(detail(page)).toContainText("launch failed")
  // The first launch and one automatic retry.
  expect(await launches(fixture, "hotel")).toBe(2)
  await hook(fixture, holds)
  await detail(page).getByRole("button", { name: "Retry" }).click()
  await results(page)
    .getByRole("button", { name: /^hotel export/i })
    .click()
  await expect(detail(page)).toContainText("Closed as obsolete")

  // A question closes from its page, and a Backlog result has no Reopen.
  await ask(page, fixture, "india")
  await openPage(page, "india")
  await closeFromPage(page)
  await gone(page, "india")
  await file(fixture, "demo", "lima", "backlog grilling")
  await results(page)
    .getByRole("button", { name: /^lima export/i })
    .click()
  await expect(detail(page)).toContainText("In a backlog")
  await expect(detail(page).getByRole("button", { name: "Reopen" })).toHaveCount(0)

  // Reopen with a note starts a judge that does not close it again.
  await file(fixture, "demo", "juliet", "close fixed")
  await results(page)
    .getByRole("button", { name: /^juliet export/i })
    .click()
  await detail(page).getByRole("button", { name: "Reopen" }).click()
  const reopen = page.getByRole("dialog", { name: "Reopen follow-up" })
  await reopen.getByRole("textbox", { name: "Note for the new judge" }).fill("Check it once more")
  await reopen.getByRole("button", { name: "Reopen", exact: true }).click()
  await expect(reopen).toHaveCount(0)
  await expect(results(page).getByRole("button", { name: /^juliet export.*Ready/i })).toBeVisible({
    timeout: 30_000,
  })
  await results(page)
    .getByRole("button", { name: /^juliet export/i })
    .click()
  await expect(detail(page).getByRole("link", { name: /^Open ticket / })).toBeVisible()
  await expect(detail(page)).not.toContainText("Closed as")
  await expect(detail(page).getByRole("button", { name: "Reopen" })).toHaveCount(0)
})
