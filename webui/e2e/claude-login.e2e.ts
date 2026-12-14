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

// The server puts its own flags before `auth login`.
const signIns = async (fixture: Fixture) =>
  (await fixture.claudeCalls()).filter(
    (c) => c.program === "claude" && c.args.at(-2) === "auth" && c.args.at(-1) === "login",
  )

const testRequestCount = async (fixture: Fixture) =>
  (await fixture.claudeCalls()).filter(
    (c) => c.program === "claude" && c.args[0] === "-p" && c.args[1] === "Reply ok",
  ).length

function alive(pid: number) {
  try {
    process.kill(pid, 0)
    return true
  } catch {
    return false
  }
}

async function recover(fixture: Fixture) {
  await fixture.claude("login", "ok")
  await fixture.claude("api", "ok")
  await fixture.claude("advance", "30s")
}

// Only this flow checks that a ticket claimed after login recovers and reaches `main`, after the fake claude login errors on two servers.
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
  expect(await signIns(fixture)).toEqual([])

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
  const testRequests = () => testRequestCount(blocked)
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

// The fake claude's link and the account it logs in to (`testutil/claudefake/signin.go`).
const SIGN_IN_LINK = "https://claude.com/cai/oauth/authorize?code=true&client_id=fake&state=fake"
const ACCOUNT = "signin@example.com"
const CODE = "secretcode#secretstate"
const BAD_CODE_LINE =
  "That doesn't look like the full code. Copy all of it, including the # in the middle."
const REFUSAL =
  "Couldn't log in: That code wasn't accepted. It may be incomplete, expired, already used, " +
  "or from an earlier sign-in attempt. Sign in again to get a new code."
const PAUSED_START_AGAIN = "Paused tickets start again by themselves."

const dialogOf = (page: Page) => page.getByRole("dialog")
const button = (page: Page, name: string) =>
  dialogOf(page).getByRole("button", { name, exact: true })
const signInLink = (page: Page) => dialogOf(page).getByRole("link", { name: "Open sign-in page" })

const openFromStrip = (page: Page) =>
  clickPastToasts(page, strip(page).getByRole("button", { name: "Log in to Claude" }))

async function sendCode(page: Page) {
  await dialogOf(page).getByRole("textbox", { name: "Code" }).fill(CODE)
  await button(page, "Log in").click()
}

// The process of sign-in number `n`, once it has started and so has read the `sign-in` mode.
async function signInPid(fixture: Fixture, n: number) {
  await expect.poll(async () => (await signIns(fixture)).length, { timeout: 30_000 }).toBe(n)
  return (await signIns(fixture))[n - 1]!.pid
}

const gone = (pid: number) => expect.poll(() => alive(pid), { timeout: 30_000 }).toBe(false)

async function ended(page: Page, title: string, text: string) {
  await expect(dialogOf(page)).toHaveAccessibleName(title, { timeout: 30_000 })
  await expect(dialogOf(page)).toContainText(text)
  await expect(button(page, "Start again")).toBeVisible()
}

async function expectSteps(page: Page) {
  const dialog = dialogOf(page)
  await expect(dialog).toHaveAccessibleName("Log in to Claude")
  const first = dialog.locator('[data-mock-part="step-1"]')
  await expect(first).toContainText("1Sign in on Claude's page", { timeout: 30_000 })
  await expect(signInLink(page)).toHaveAttribute("href", SIGN_IN_LINK)
  await expect(button(page, "Copy link")).toBeVisible()
  const second = dialog.locator('[data-mock-part="step-2"]')
  await expect(second).toContainText("2Paste the code that page shows")
  await expect(second.getByRole("textbox", { name: "Code" })).toHaveValue("")
  await expect(button(page, "Cancel sign-in")).toBeVisible()
  await expect(button(page, "Log in")).toBeDisabled()
}

async function cancel(page: Page, pid: number) {
  await button(page, "Cancel sign-in").click()
  await expect(dialogOf(page)).toHaveCount(0)
  await gone(pid)
}

async function claudeSettings(page: Page) {
  await go(page, "#/settings/claude")
  await landed(page, /#\/settings\/claude$/, "Claude login")
}

test("246. Claude web sign-in", async ({ page, start }) => {
  test.setTimeout(240_000)
  // The flow reloads the page itself once.
  const fixture = await start("claude-login", { shape: "logged-out", reloads: 1 })
  await expect(strip(page)).toContainText("Claude is logged out", { timeout: 30_000 })
  let count = 0
  const next = () => signInPid(fixture, ++count)

  for (const [width, height] of [
    [390, 844],
    [1280, 800],
  ] as const) {
    await page.setViewportSize({ width, height })
    await openFromStrip(page)
    await expectSteps(page)
    // A phone has the dialog as a sheet on the bottom edge; a wide screen centers it.
    await expect
      .poll(async () => {
        const box = (await dialogOf(page).boundingBox())!
        return [Math.round(box.width), Math.round(box.y + box.height) === height]
      })
      .toEqual(width === 390 ? [390, true] : [460, false])
    await cancel(page, await next())
  }

  await openFromStrip(page)
  await expectSteps(page)
  const shared = await next()
  await button(page, "Close").click()
  await expect(dialogOf(page)).toHaveCount(0)
  await page.reload()
  await openFromStrip(page)
  await expectSteps(page)

  const other = await page
    .context()
    .browser()!
    .newContext({ ignoreHTTPSErrors: true, storageState: await page.context().storageState() })
  try {
    const second = await other.newPage()
    await second.goto(`${page.url().split("#")[0]!}#/settings/claude`)
    await landed(second, /#\/settings\/claude$/, "Claude login")
    await expect(second.getByText("Signing in", { exact: true })).toBeVisible()
    await clickPastToasts(second, second.getByRole("button", { name: "Continue sign-in" }))
    await expectSteps(second)
    expect((await signIns(fixture)).length).toBe(count)

    await cancel(page, shared)
    await expect(dialogOf(second)).toHaveCount(0, { timeout: 30_000 })
    await expect(second.getByText("Logged out", { exact: true })).toBeVisible()
    await expect(strip(second)).toContainText("Claude is logged out")
  } finally {
    await other.close()
  }

  await fixture.claude("sign-in", "bad-code")
  await openFromStrip(page)
  await expectSteps(page)
  const badCode = await next()
  await sendCode(page)
  await expect(dialogOf(page).getByRole("alert")).toHaveText(BAD_CODE_LINE, { timeout: 30_000 })
  await expect(signInLink(page)).toHaveAttribute("href", SIGN_IN_LINK)
  expect(alive(badCode)).toBe(true)
  await cancel(page, badCode)

  await fixture.claude("sign-in", "refused-code")
  await openFromStrip(page)
  await expectSteps(page)
  const refused = await next()
  await sendCode(page)
  await ended(page, "Login failed", REFUSAL)
  await gone(refused)

  await button(page, "Start again").click()
  await expectSteps(page)
  await cancel(page, await next())

  await fixture.claude("sign-in", "fail")
  await openFromStrip(page)
  await next()
  await ended(page, "Login failed", "Couldn't log in: Token exchange failed (500)")

  await fixture.claude("sign-in", "ok")
  await button(page, "Start again").click()
  await expectSteps(page)
  const expiring = await next()
  await fixture.claude("advance", "15m")
  await ended(
    page,
    "Sign-in expired",
    "A sign-in stays open for 15 minutes. Your login did not change.",
  )
  await gone(expiring)

  await fixture.claude("sign-in", "no-link")
  await button(page, "Start again").click()
  await next()
  await expect(dialogOf(page).getByRole("status", { name: "Starting sign-in" })).toBeVisible()
  await fixture.claude("advance", "60s")
  await ended(page, "Login failed", "Claude showed no sign-in link.")

  await fixture.claude("sign-in", "ok")
  await button(page, "Start again").click()
  await expectSteps(page)
  const beforeRestart = await next()
  expect(alive(beforeRestart)).toBe(true)
  await fixture.claude("restart", "")
  await ended(page, "Login failed", "gx restarted. Your login did not change.")
  for (const { pid } of await signIns(fixture)) await gone(pid)

  await button(page, "Start again").click()
  await expectSteps(page)
  await next()
  const tested = await testRequestCount(fixture)
  await sendCode(page)
  await expect(dialogOf(page)).toHaveAccessibleName("Logged in to Claude", { timeout: 30_000 })
  await expect(dialogOf(page)).toContainText(`Account${ACCOUNT}`)
  await expect(dialogOf(page)).toContainText("PlanPro")
  await expect(dialogOf(page)).toContainText(PAUSED_START_AGAIN)
  await expect.poll(() => testRequestCount(fixture), { timeout: 30_000 }).toBe(tested + 1)
  const stored = await page.evaluate(() =>
    JSON.stringify([Object.entries(sessionStorage), Object.entries(localStorage)]),
  )
  expect(stored).not.toContain("oauth/authorize")
  expect(stored).not.toContain("secretcode")

  // The end-of-test reload count reads the last server's page, which keeps the same allowance.
  const loggedIn = await start("claude-login", { reloads: 1 })
  await claudeSettings(page)
  await clickPastToasts(page, page.getByRole("button", { name: "Log in again" }))
  await expectSteps(page)
  await signInPid(loggedIn, 1)
  await sendCode(page)
  await expect(dialogOf(page)).toHaveAccessibleName("Logged in to Claude", { timeout: 30_000 })
  await expect(dialogOf(page)).toContainText(`Account${ACCOUNT}`)
  await expect(dialogOf(page)).not.toContainText(PAUSED_START_AGAIN)
  await button(page, "Done").click()
  await expect(page.getByText(`${ACCOUNT} · Pro plan`)).toBeVisible({ timeout: 30_000 })
})

const lockedStrip = (page: Page) => page.locator('[data-mock-part="strip-keychain"]')
const endingStrip = (page: Page) => page.locator('[data-mock-part="strip-expires"]')
const UNLOCK = "open Keychain Access and choose “Unlock Keychain “login”…”."

const checkFromStrip = (page: Page) =>
  clickPastToasts(page, lockedStrip(page).getByRole("button", { name: "Check again" }))

// Noon of the date a strip shows as "Dec 26", so that no advance lands next to a midnight.
function noonOf(shownDate: string) {
  const year = new Date().getFullYear()
  const noon = new Date(`${shownDate}, ${year} 12:00`)
  if (noon.getTime() < Date.now()) noon.setFullYear(year + 1)
  return noon.getTime()
}

async function expectEnding(page: Page, title: string | RegExp, detail: string, close: number) {
  const row = endingStrip(page)
  await expect(row).toContainText(title, { timeout: 30_000 })
  await expect(row).toContainText(detail)
  await expect(row.getByRole("button", { name: "Log in again" })).toBeVisible()
  await expect(row.getByRole("button", { name: "Close" })).toHaveCount(close)
}

// A login that works until the keychain locks, found by the check before a sign-in.
async function startLockedSignIn(page: Page, fixture: Fixture) {
  await claudeSettings(page)
  await expect(page.getByText("Logged in", { exact: true })).toBeVisible({ timeout: 30_000 })
  await fixture.claude("keychain", "locked")
  await clickPastToasts(page, page.getByRole("button", { name: "Log in again" }))
  const dialog = dialogOf(page)
  await expect(dialog).toHaveAccessibleName("The keychain is locked", { timeout: 30_000 })
  await expect(dialog).toContainText(UNLOCK)
  await expect(dialog).toContainText(
    "Claude cannot save a new login until then. The keychain may still use an old Mac password.",
  )
  await expect(dialog.locator('[data-mock-part="actions"]').getByRole("button")).toHaveText([
    "Close",
    "Check again",
  ])
  await expect(dialog.getByRole("link")).toHaveCount(0)
  expect(await signIns(fixture)).toEqual([])
}

test("Claude locked keychain and early warning", async ({ page, start }) => {
  test.setTimeout(240_000)

  const locked = await start("claude-login", { shape: "locked" })
  const row = lockedStrip(page)
  await expect(row).toContainText("The keychain on the gx Mac is locked", { timeout: 30_000 })
  await expect(row).toContainText(
    `gx starts no new Claude tickets. On the gx Mac, ${UNLOCK} ` +
      "The keychain may still use an old Mac password.",
  )
  await claudeSettings(page)
  await expect(page.getByText("Keychain locked", { exact: true })).toBeVisible()
  await checkFromStrip(page)
  await expect(row).toContainText("Still locked.", { timeout: 30_000 })
  await locked.claude("keychain", "unlocked")
  await locked.claude("api", "unreachable")
  await checkFromStrip(page)
  await expect(row).toContainText("Could not check the login. gx tries again.", { timeout: 30_000 })
  await expect(row).toContainText("The keychain on the gx Mac is locked")
  await locked.claude("api", "ok")
  await checkFromStrip(page)
  await expect(row).toHaveCount(0, { timeout: 30_000 })

  const relocked = await start("claude-login", { shape: "locked" })
  await expect(row).toBeVisible({ timeout: 30_000 })
  await relocked.claude("login", "logged-out")
  await relocked.claude("api", "logged-out")
  await relocked.claude("keychain", "unlocked")
  await checkFromStrip(page)
  await expect(strip(page)).toContainText("Claude is logged out", { timeout: 30_000 })
  await expect(row).toHaveCount(0)
  const loggedOutPosts = async () =>
    (await relocked.chatPosts("slack")).filter((t) => t.includes("Claude is logged out")).length
  await expect.poll(loggedOutPosts, { timeout: 30_000 }).toBe(1)

  // The flow reloads the page itself once.
  const ending = await start("claude-login", { shape: "ending", reloads: 1 })
  // Before the close click, which starts the timer that ends the hide.
  await page.clock.install()
  const warning = endingStrip(page)
  const before = /Claude login may end in \d+ days?/
  await expectEnding(page, "Claude login may end in 7 days", "so agents keep running.", 1)
  const detail = /Log in again before (\w+ \d+) so agents keep running\./
  await expect(warning).toContainText(detail)
  const shownDate = detail.exec((await warning.textContent())!)![1]!
  // Taken before the close, so the second browser has the login but not the hide.
  const storageState = await page.context().storageState()
  await clickPastToasts(page, warning.getByRole("button", { name: "Close" }))
  await expect(warning).toHaveCount(0)
  await claudeSettings(page)
  await page.reload()
  // The chip shows that the warning has arrived, so a missing strip is the hide.
  await expect(page.getByText(`May end ${shownDate}`, { exact: true })).toBeVisible()
  await expect(warning).toHaveCount(0)
  const other = await page
    .context()
    .browser()!
    .newContext({ ignoreHTTPSErrors: true, storageState })
  try {
    const second = await other.newPage()
    await second.goto(page.url())
    await expect(endingStrip(second)).toContainText(before, { timeout: 30_000 })
  } finally {
    await other.close()
  }
  await expect(warning).toHaveCount(0)

  await page.clock.fastForward("24:00:00")
  await ending.claude("advance", "24h")
  await expectEnding(page, "Claude login may end in 6 days", `before ${shownDate}`, 1)

  // The server's clock is already 24 hours ahead of this process's.
  const toShownDate = Math.round((noonOf(shownDate) - Date.now()) / 60_000) - 24 * 60
  await ending.claude("advance", `${toShownDate}m`)
  await expectEnding(
    page,
    "Claude login may end today",
    "Log in again now so agents keep running.",
    0,
  )
  await ending.claude("advance", "24h")
  await expectEnding(page, "Claude login may have ended", "Log in again so agents keep running.", 0)
  const explain = await ending.cli("server", "tickets", "explain", "demo:login-epic/02")
  expect(explain).toContain("concurrency cap")
  expect(explain).not.toMatch(/Claude login|keychain/)

  await ending.claude("sign-in", "ok")
  await ending.claude("login-ends", "30")
  await clickPastToasts(page, warning.getByRole("button", { name: "Log in again" }), dialogOf(page))
  await expectSteps(page)
  await signInPid(ending, 1)
  await sendCode(page)
  await expect(dialogOf(page)).toHaveAccessibleName("Logged in to Claude", { timeout: 30_000 })
  await button(page, "Done").click()
  await expect(warning).toHaveCount(0, { timeout: 30_000 })

  const ok = await start("claude-login")
  await startLockedSignIn(page, ok)
  await ok.claude("keychain", "unlocked")
  await ok.claude("login", "logged-out")
  await ok.claude("api", "logged-out")
  await button(page, "Check again").click()
  await expectSteps(page)
  const open = await signInPid(ok, 1)
  expect(alive(open)).toBe(true)
  await ok.claude("keychain", "locked")
  await ok.claude("advance", "5m")
  await expect(dialogOf(page)).toHaveAccessibleName("The keychain is locked", { timeout: 30_000 })
  await expect(signInLink(page)).toHaveCount(0)
  await gone(open)

  const again = await start("claude-login")
  await startLockedSignIn(page, again)
  await again.claude("keychain", "unlocked")
  await again.claude("login", "ok")
  await again.claude("api", "ok")
  await button(page, "Check again").click()
  await expect(dialogOf(page)).toHaveAccessibleName("Logged in to Claude", { timeout: 30_000 })
  expect(await signIns(again)).toEqual([])
})
