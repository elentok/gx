import type { Page } from "@playwright/test"
import { sessions } from "./agentsKit"
import { expect, landed, nav, test, type Fixture } from "./fixture"
import { goto } from "./sidebarKit"

// Titled "N. " flat (no describe) so `gx brief playwright` can filter by number.

const SLUG = "promote-design"
const ADDRESS = `demo:${SLUG}`
const DESIGN_HASH = `#/d/${ADDRESS}`
const DESIGN_URL = new RegExp(`#/d/${ADDRESS}$`)
const INITIATIVE_URL = new RegExp(`#/initiatives/${ADDRESS}$`)

// Only the server's answer names the steps. Promoting before it makes this a later visit, which goes
// to the Initiative.
async function openDesign(page: Page) {
  await goto(page, DESIGN_HASH)
  await expect(page.getByRole("region", nav("Progress"))).toContainText("Chart")
}

const promote = (fixture: Fixture, ...flags: string[]) =>
  fixture.cli("designs", "promote", ADDRESS, "--findings", "Too big for one design.", ...flags)

test("247. Promote to Initiative", async ({ page, start }) => {
  const web = await start("promote-web")
  const [old] = await sessions(web)

  await goto(page, "#/epics")
  await landed(page, /#\/epics$/, "Epics")
  await openDesign(page)
  await promote(web)

  // The open page moves to the new session, and Back skips the Design page.
  await expect(page).toHaveURL(/#\/agents\/[^/]+$/)
  const started = (await sessions(web)).filter((s) => s.id !== old!.id)
  expect(started).toHaveLength(1)
  await expect(page).toHaveURL(new RegExp(`#/agents/${started[0]!.id}$`))
  await page.goBack()
  await landed(page, /#\/epics$/, "Epics")

  // A later visit to the old address leads to the Initiative.
  await goto(page, DESIGN_HASH)
  await landed(page, INITIATIVE_URL, SLUG)

  // With no Codex to run, the new session cannot start.
  const noAgent = await start("promote-no-agent", { fakecodex: false })
  await openDesign(page)
  await expect(page).toHaveURL(DESIGN_URL)
  const result = JSON.parse(await promote(noAgent, "--json")) as { start_error?: string }
  expect(result.start_error).toBeTruthy()

  await landed(page, INITIATIVE_URL, SLUG)
  const failure = page.getByText(`The session did not start: ${result.start_error}`)
  const button = page.getByRole("button", nav("Start session"))
  await expect(failure).toBeVisible()
  await expect(button).toBeVisible()
  await expect
    .poll(async () => {
      const [text, below] = await Promise.all([failure.boundingBox(), button.boundingBox()])
      return !!text && !!below && text.y + text.height <= below.y
    })
    .toBe(true)
})

type Unfinished = { address: string; error: string; copy_path: string }

test("248. A failed promote and Try again", async ({ page, start }) => {
  const web = await start("promote-hooks", { reloads: 1 })
  const [old] = await sessions(web)
  await openDesign(page)
  await web.forkHook("promote-create-fail", true)
  await expect(promote(web)).rejects.toThrow()
  const snapshot = JSON.parse(await web.cli("server", "snapshot", "--json")) as {
    unfinished_promotes: Unfinished[]
  }
  const [failed] = snapshot.unfinished_promotes

  const notice = page
    .getByRole("status")
    .filter({ hasText: "Promote to Initiative did not finish" })
  const retry = notice.getByRole("button", nav("Try again"))
  const noticeShown = async () => {
    await expect(notice).toContainText(failed!.error)
    await expect(notice).toContainText(`Initiative: ${ADDRESS}`)
    await expect(notice).toContainText(`Saved copy: ${failed!.copy_path}`)
    await expect(retry).toBeVisible()
  }
  await goto(page, "#/epics")
  await landed(page, /#\/epics$/, "Epics")
  await noticeShown()
  await goto(page, "#/agents")
  await landed(page, /#\/agents$/, "Agents")
  await noticeShown()
  await goto(page, DESIGN_HASH)
  await landed(page, DESIGN_URL, SLUG)
  await noticeShown()
  await page.reload()
  await landed(page, DESIGN_URL, SLUG)
  await noticeShown()

  // The old session's end shows that the page has drawn, so an absent control is not just a late one.
  await expect(page.getByRole("region", nav("Session failure"))).toContainText("Session ended")
  for (const name of ["Start design session", "Restore", "New session"])
    await expect(page.getByRole("button", nav(name))).toHaveCount(0)
  await expect(page.getByRole("button", { name: /^Continue/ })).toHaveCount(0)
  await page.getByRole("button", nav("More actions")).click()
  await expect(page.getByRole("menu")).toBeVisible()
  await expect(page.getByRole("menuitem", { name: /New session|Restore|Continue/ })).toHaveCount(0)
  await page.keyboard.press("Escape")

  // The error text does not change, so only the response shows that the attempt ran.
  const answered = page.waitForResponse((r) => r.url().endsWith("/v1/designs/promote-retry"))
  await retry.click()
  await answered
  await expect(retry).toBeEnabled()
  await noticeShown()

  await web.forkHook("promote-create-fail", false)
  // From another page: the open Design page also moves by itself, which would hide a dead button.
  await goto(page, "#/epics")
  await landed(page, /#\/epics$/, "Epics")
  await retry.click()
  await expect(page).toHaveURL(/#\/agents\/[^/]+$/)
  const started = (await sessions(web)).filter((s) => s.id !== old!.id)
  expect(started).toHaveLength(1)
  await expect(page).toHaveURL(new RegExp(`#/agents/${started[0]!.id}$`))
  await goto(page, "#/epics")
  await landed(page, /#\/epics$/, "Epics")
  await expect(notice).toHaveCount(0)
})
