import { execFile } from "node:child_process"
import { promisify } from "node:util"
import type { Page } from "@playwright/test"
import { go, sessions } from "./agentsKit"
import { expect, landed, test, toasts, type Fixture } from "./fixture"

const run = promisify(execFile)

const RUNNING = "demo:login-epic/01"
const COMMIT = `work on ${RUNNING}`

// The logout toast is a status with the same text, so the text alone matches both.
const strip = (page: Page) => page.locator('[data-mock-part="strip-logged-out"]')

const gitLog = async (fixture: Fixture, ...revs: string[]) =>
  (await run("git", ["-C", fixture.repo, "log", "--format=%s", ...revs])).stdout.split("\n")

const status = async (fixture: Fixture, address: string) =>
  /^status: (\S+)$/m.exec(await fixture.cli("tickets", "show", address))?.[1]

const session = async (fixture: Fixture, name: string) =>
  (await sessions(fixture)).find((s) => s.name === name)

test("245. Claude logout and recovery", async ({ page, start }) => {
  test.setTimeout(150_000)
  const fixture = await start("claude-login")
  await go(page, "#/epics")
  await landed(page, /#\/epics$/, "Epics")

  await expect
    .poll(async () => (await session(fixture, "login-epic-iter-01"))?.status.state, {
      timeout: 30_000,
    })
    .toBe("working")
  await expect.poll(() => gitLog(fixture, "--all")).toContain(COMMIT)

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
  expect(await gitLog(fixture, "HEAD")).not.toContain(COMMIT)
  await expect(page.getByRole("form", { name: "Recovery actions" })).toHaveCount(0)
  await expect(page.getByText(/Paused ·/)).toHaveCount(0)
})
