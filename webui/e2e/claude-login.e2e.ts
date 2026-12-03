import { execFile } from "node:child_process"
import { promisify } from "node:util"
import type { Page } from "@playwright/test"
import { chatOf, go, messageBox, REPLY, sendButton, sessions } from "./agentsKit"
import { clickPastToasts, expect, landed, test, toasts, type Fixture } from "./fixture"

const run = promisify(execFile)

const RUNNING = "demo:login-epic/01"
const COMMIT = `work on ${RUNNING}`
// Where gx merges a finished ticket of the epic.
const EPIC_BRANCH = "login-epic"

// The logout toast is a status with the same text, so the text alone matches both.
const strip = (page: Page) => page.locator('[data-mock-part="strip-logged-out"]')

const gitLog = async (fixture: Fixture, ...revs: string[]) =>
  (await run("git", ["-C", fixture.repo, "log", "--format=%s", ...revs])).stdout.split("\n")

const status = async (fixture: Fixture, address: string) =>
  /^status: (\S+)$/m.exec(await fixture.cli("tickets", "show", address))?.[1]

const session = async (fixture: Fixture, name: string) =>
  (await sessions(fixture)).find((s) => s.name === name)

async function recover(fixture: Fixture) {
  await fixture.claude("login", "ok")
  await fixture.claude("api", "ok")
  await fixture.claude("advance", "30s")
}

test("245. Claude logout and recovery", async ({ page, start }) => {
  test.setTimeout(200_000)
  const fixture = await start("claude-login")
  await go(page, "#/epics")
  await landed(page, /#\/epics$/, "Epics")

  await expect
    .poll(async () => (await session(fixture, "login-epic-iter-01"))?.status.state, {
      timeout: 30_000,
    })
    .toBe("working")
  await expect.poll(() => gitLog(fixture, "--all")).toContain(COMMIT)
  const queueConversation = (
    await chatOf(fixture, (await session(fixture, "login-epic-iter-01"))!.id)
  ).conversation_id

  await fixture.claude("api", "logged-out")
  await fixture.claude("login", "logged-out")
  await fixture.claude("turn", RUNNING)

  const toast = toasts(page).filter({ hasText: "Claude is logged out" })
  await toast.getByRole("button", { name: "Open" }).click({ timeout: 30_000 })
  await landed(page, /#\/settings\/claude$/, "Claude login")
  await expect(page.getByRole("dialog")).toHaveCount(0)
  expect(
    (await fixture.claudeCalls()).filter((c) => c.args[0] === "auth" && c.args[1] === "login"),
  ).toEqual([])

  for (const [hash, url] of [
    ["#/epics", /#\/epics$/],
    ["#/e/demo:login-epic", /#\/e\/demo:login-epic$/],
    [`#/t/${RUNNING}`, /#\/t\/demo:login-epic\/01$/],
    ["#/agents", /#\/agents$/],
    ["#/d/demo:login-design", /#\/d\/demo:login-design/],
    ["#/stats", /#\/stats/],
    ["#/settings", /#\/settings\/.+/],
  ] as const) {
    await go(page, hash)
    await expect(page).toHaveURL(url)
    await expect(strip(page)).toContainText("Claude is logged out")
    await expect(strip(page)).toContainText("Claude tickets are paused until you log in.")
    await expect(strip(page).getByRole("button", { name: "Log in to Claude" })).toBeVisible()
  }

  await go(page, `#/t/${RUNNING}`)
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible()
  expect(await status(fixture, RUNNING)).toBe("claimed")
  expect(await gitLog(fixture, EPIC_BRANCH)).not.toContain(COMMIT)
  await expect(page.getByRole("form", { name: "Recovery actions" })).toHaveCount(0)
  await expect(page.getByText(/Paused ·/)).toHaveCount(0)

  const chat = (await session(fixture, "login-chat"))!
  const conversation = (await chatOf(fixture, chat.id)).conversation_id
  await go(page, `#/agents/${chat.id}`)
  await messageBox(page).fill("still there?")
  await clickPastToasts(page, sendButton(page))
  const failure = page.getByRole("region", { name: "Session failure" })
  const retry = failure.getByRole("button", { name: "Retry" })
  await expect(failure).toContainText("Claude is logged out", { timeout: 30_000 })
  await expect(failure).toContainText("Log in to Claude, then Retry.")
  await expect(retry).toBeDisabled()
  const sent = await fixture.input(conversation)
  expect(await fixture.input(queueConversation)).not.toContain("continue")

  await recover(fixture)
  await expect(strip(page)).toHaveCount(0, { timeout: 30_000 })
  await expect
    .poll(() => fixture.input(queueConversation), { timeout: 30_000 })
    .toContain("continue")
  await expect.poll(() => status(fixture, RUNNING), { timeout: 30_000 }).toBe("done")
  expect(await gitLog(fixture, EPIC_BRANCH)).toContain(COMMIT)
  await expect(failure).toContainText("Claude login error")
  await expect(failure).toContainText("Claude login works again. Retry to continue.")
  expect(await fixture.input(conversation)).toBe(sent)

  const replies = page.getByText(REPLY)
  await expect(replies).toHaveCount(1)
  await clickPastToasts(page, retry)
  await expect(replies).toHaveCount(2, { timeout: 30_000 })
  await expect(page.getByText("claude /login")).toHaveCount(0)

  const blocked = await start("claude-login", { shape: "logged-out" })
  const explain = () => blocked.cli("server", "tickets", "explain", "demo:login-epic/02")
  const testRequests = async () =>
    (await blocked.claudeCalls()).filter(
      (c) => c.program === "claude" && c.args[0] === "-p" && c.args[1] === "Reply ok",
    ).length
  const restored = async () =>
    (await blocked.chatPosts("slack")).filter((t) => t.includes("Claude login works again")).length
  await expect(strip(page)).toContainText("Claude is logged out", { timeout: 30_000 })
  await expect.poll(explain).toContain("waiting for Claude login")
  // The server starts blocked, so it sends one failing test request at startup.
  await expect.poll(testRequests).toBe(1)
  expect(await restored()).toBe(0)

  await recover(blocked)
  await expect(strip(page)).toHaveCount(0, { timeout: 30_000 })
  await expect.poll(explain, { timeout: 30_000 }).not.toContain("waiting for Claude login")
  await expect.poll(restored, { timeout: 30_000 }).toBe(1)
  expect(await testRequests()).toBe(2)
})
