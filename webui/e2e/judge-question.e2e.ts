import { expect, test } from "./fixture"
import type { Fixture } from "./fixture"
import type { Page } from "@playwright/test"
import { execFile } from "node:child_process"
import { mkdir, writeFile } from "node:fs/promises"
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

test("235. Judge question and failure: questions", async ({ page, start }) => {
  const fixture = await start("judge", {
    shape: "run",
    config: { "execution-queue.max-judges": "8" },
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
  // Both transports post once each, so one notice is two posts.
  await expect
    .poll(
      async () => (await fixture.chatPosts()).filter((p) => p.includes("A Judge asks")).length,
      {
        timeout: 30_000,
      },
    )
    .toBe(2)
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
