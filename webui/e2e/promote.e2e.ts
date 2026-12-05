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
