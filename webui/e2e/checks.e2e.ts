import { execFileSync } from "node:child_process"
import { mkdirSync, readFileSync, rmSync, writeFileSync } from "node:fs"
import { join } from "node:path"
import type { Locator, Page } from "@playwright/test"
import { dismissToasts, epicsButton, expect, landed, nav, test, toasts } from "./fixture"

const banner = (page: Page) => page.getByRole("region", nav("Missing check config"))

const RECOMMENDED = "Affected runs skip most tests. A daily full run is recommended."

const missing = async (fixture: { cli(...a: string[]): Promise<string> }, project: string) =>
  /"missing":\s*true/.test(await fixture.cli("server", "checks", "--project", project, "--json"))

/** Filters the epics page to one project, or to all of them with "". The picker is a checkbox popover. */
const pickProject = async (page: Page, project: string) => {
  await page.getByRole("button", nav("Project")).click()
  const list = page.getByRole("dialog", nav("Projects"))
  const all = list.getByRole("button", nav("All projects"))
  if (await all.isEnabled()) await all.click()
  if (project) await list.getByRole("checkbox", nav(project)).check()
  await page.keyboard.press("Escape")
  await expect(list).toHaveCount(0)
}

const openSetup = async (page: Page, project: string) => {
  await pickProject(page, project)
  await banner(page).getByRole("button", nav("Set up checks")).click()
  const dialog = page.getByRole("dialog", nav(`Set up checks · ${project}`))
  await expect(dialog).toBeVisible()
  return dialog
}

const phoneFits = async (page: Page, dialog: Locator) => {
  for (const kind of ["Format", "Lint", "Typecheck", "Test"]) {
    const row = dialog.getByRole("group", nav(kind))
    const label = (await row.locator("b").boundingBox())!
    const field = (await row.getByRole("combobox").boundingBox())!
    expect(field.y).toBeGreaterThanOrEqual(label.y + label.height)
  }
  const box = (await dialog.boundingBox())!
  expect(box.x + box.width).toBeLessThanOrEqual(400)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(400)
  await expect.poll(() => dialog.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
}

// One server start for what needs the server, git and a real layout. Moved to vitest: banner text and
// buttons (64, 65, 66) in EpicsPageChecks.test.tsx; the dialog's rows and "keep gx defaults" (68) in
// SetupDialog.test.tsx.
test("67. Set up checks, save to repo (and 68. save to project.json, 69. refused commit, 70. phone)", async ({
  page,
  start,
}) => {
  const fixture = await start("checks-missing")

  // All projects: the server's list order.
  await expect(banner(page).getByRole("listitem")).toHaveText([/^auto/, /^demo/])

  // Wide screens keep the banner's buttons on the text's row, to its right (a layout measure jsdom lacks).
  await pickProject(page, "demo")
  await page.setViewportSize({ width: 1100, height: 800 })
  const b = banner(page)
  const text = (await b.locator("p").boundingBox())!
  const notNow = (await b.getByRole("button", nav("Not now")).boundingBox())!
  expect(notNow.x).toBeGreaterThanOrEqual(text.x + text.width)
  expect(notNow.y).toBeLessThan(text.y + text.height)

  // 70: the dialog at phone width, before anything is saved.
  await page.setViewportSize({ width: 400, height: 800 })
  const projects: { name: string; repo: string }[] = JSON.parse(
    await fixture.cli("project", "list", "--json"),
  )
  const repo = projects.find((p) => p.name === "demo")!.repo
  const file = join(repo, ".gx", "config.json")
  const draft = '{"checks":{"test":{"full":"make draft"}}}\n'
  const head = () => execFileSync("git", ["-C", repo, "rev-parse", "HEAD"]).toString()
  const before = head()

  const dialog = await openSetup(page, "demo")
  await phoneFits(page, dialog)

  // 69: an uncommitted draft file makes the commit refuse; the dialog stays and HEAD does not move.
  mkdirSync(join(repo, ".gx"), { recursive: true })
  writeFileSync(file, draft)
  await dialog.getByRole("button", nav("Save")).click()
  await expect(dialog.getByRole("alert")).toBeVisible()
  await expect(dialog).toBeVisible()
  await expect(banner(page)).toBeVisible()
  expect(head()).toBe(before)
  expect(readFileSync(file, "utf8")).toBe(draft)
  rmSync(file)
  // At phone width the refusal toast sits over the Save button; dismiss it as a user would.
  await toasts(page).getByRole("button", nav("Dismiss notification")).click()

  // The two onboarding questions are separate groups; the note shows while no Daily full check exists.
  const verify = dialog.getByRole("radiogroup", nav("Verify tests"))
  const dailyRun = dialog.getByRole("radiogroup", nav("Daily full run"))
  await expect(verify).toBeVisible()
  await expect(dailyRun).toBeVisible()
  await expect(dialog.getByText(RECOMMENDED)).toBeVisible()
  await dailyRun.getByRole("radio", nav("Yes")).check()

  // 67: the real save commits .gx/config.json on main.
  await expect(
    dialog.getByRole("radio", { name: /Commit \.gx\/config\.json on main/ }),
  ).toBeChecked()
  await dialog.getByRole("button", nav("Save")).click()
  await expect(toasts(page).filter({ hasText: "Committed .gx/config.json on main" })).toBeVisible()
  await expect(dialog).toHaveCount(0)
  await expect(banner(page)).toHaveCount(0)
  expect(await missing(fixture, "demo")).toBe(false)
  expect(head()).not.toBe(before)
  // Daily full run Yes made one Daily full check Schedule: every day at 02:00, Late limit 2 hours.
  const made = JSON.parse(await fixture.cli("schedules", "show", "demo:daily-full-check", "--json"))
  expect(made.schedule).toMatchObject({
    action: "daily-full-check",
    times: ["02:00"],
    late_limit_hours: 2,
  })
  expect(made.schedule.days).toHaveLength(7)

  // 68: project `auto` already has a Daily full check Schedule, so its dialog asks no daily question
  // and shows no recommendation (the toggle and its note live only in this dialog, not in Settings).
  await fixture.cli(
    "schedules",
    "create",
    "--project",
    "auto",
    "--action",
    "daily-full-check",
    "--name",
    "Auto daily",
    "--day",
    "every-day",
    "--time",
    "02:00",
  )
  const auto = await openSetup(page, "auto")
  await expect(auto.getByRole("radiogroup", nav("Verify tests"))).toBeVisible()
  await expect(auto.getByRole("radiogroup", nav("Daily full run"))).toHaveCount(0)
  await expect(auto.getByText(RECOMMENDED)).toHaveCount(0)
  // 68: project `auto` saves to gx's project.json.
  await auto.getByRole("radio", { name: /Keep it in gx's project\.json/ }).check()
  await auto.getByRole("button", nav("Save")).click()
  await expect(auto).toHaveCount(0)
  await expect(banner(page)).toHaveCount(0)
  expect(await missing(fixture, "auto")).toBe(false)
})

const noSideScroll = (page: Page, limit: number) =>
  expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth))
    .toBeLessThanOrEqual(limit)

// Vitest covers the rows, the marks and the dialogs' states; this flow needs the real server, real
// folders and a real git repo, and the layout at phone width.
test("266. Projects page journey", async ({ page, start }) => {
  const fixture = await start("checks-missing")
  await epicsButton(page).click()
  await page.getByRole("menuitem", nav("Projects")).click()
  await landed(page, /#\/projects$/, "Projects")
  await expect(page.getByRole("button", nav("checks missing for auto"))).toBeVisible()
  await expect(page.getByRole("button", nav("checks missing for demo"))).toBeVisible()

  // Scan demo with an Agent: its chat opens, and a second visit opens that same chat.
  const demoSetup = page.getByRole("dialog", nav("Set up checks · demo"))
  await page.getByRole("button", nav("checks missing for demo")).click()
  await demoSetup.getByRole("button", nav("Scan with an Agent")).click()
  await expect(demoSetup).toHaveCount(0)
  await expect(page).toHaveURL(/#\/agents\/./)
  await expect(page.getByText("check-scan-demo").first()).toBeVisible()
  const chatUrl = page.url()
  await epicsButton(page).click()
  await page.getByRole("menuitem", nav("Projects")).click()
  await landed(page, /#\/projects$/, "Projects")
  await page.getByRole("button", nav("checks missing for demo")).click()
  await expect(demoSetup.getByText("A scan chat for this project is already open.")).toBeVisible()
  await demoSetup.getByRole("button", nav("Open scan chat")).click()
  await expect(demoSetup).toHaveCount(0)
  await expect(page).toHaveURL(chatUrl)
  await page.goto(new URL("#/projects", page.url()).href)
  await landed(page, /#\/projects$/, "Projects")

  const addButton = page.getByRole("button", nav("Add project"))
  await addButton.click()
  const add = page.getByRole("dialog", nav("Add project"))
  const field = add.getByRole("textbox", nav("Folder"))
  await expect(field).toHaveValue(/\/$/)
  const home = await field.inputValue()

  // Real folders under HOME: a git repo with a test script, a plain folder, a hidden one, .ssh and a file.
  const repo = join(home, "ppjrepo")
  mkdirSync(repo)
  writeFileSync(join(repo, "package.json"), JSON.stringify({ scripts: { test: "vitest run" } }))
  const git = (...a: string[]) => execFileSync("git", ["-C", repo, ...a])
  git("init", "-b", "main")
  git("add", ".")
  git("-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-m", "init")
  mkdirSync(join(home, "ppjplain"))
  mkdirSync(join(home, ".ppjhidden"), { recursive: true })
  mkdirSync(join(home, ".ssh"), { recursive: true })
  writeFileSync(join(home, "ppjfile.txt"), "x")

  // Folders only: no file name, no .ssh, no hidden folder.
  await field.fill(`${home}pp`)
  const folders = add.getByRole("group", nav("Folders"))
  await expect(folders.getByRole("button", nav("ppjrepo"))).toBeVisible()
  await expect(folders.getByRole("button", nav("ppjplain"))).toBeVisible()
  await expect(folders.getByRole("button", nav("ppjfile.txt"))).toHaveCount(0)
  await field.fill(home)
  await expect(folders.getByRole("button", nav("ppjrepo"))).toBeVisible()
  await expect(folders.getByRole("button", nav(".ssh"))).toHaveCount(0)
  await expect(folders.getByRole("button", nav(".ppjhidden"))).toHaveCount(0)

  // Pick the repo and add: the checks dialog opens on its own with the test command found.
  await field.fill(`${home}ppjr`)
  await folders.getByRole("button", nav("ppjrepo")).click()
  await expect(field).toHaveValue(`${repo}/`)
  await add.getByRole("button", nav("Add")).click()
  const setup = page.getByRole("dialog", nav("Set up checks · ppjrepo"))
  await expect(setup).toBeVisible()
  await expect(add).toHaveCount(0)
  await expect(setup.getByRole("combobox", nav("Test command"))).toHaveValue("npm run test")
  expect(await missing(fixture, "ppjrepo")).toBe(true)

  // Save to project.json: the mark goes away.
  await setup.getByRole("radio", { name: /Keep it in gx's project\.json/ }).check()
  await setup.getByRole("button", nav("Save")).click()
  await expect(setup).toHaveCount(0)
  await expect(page.getByRole("button", nav("checks missing for ppjrepo"))).toHaveCount(0)
  expect(await missing(fixture, "ppjrepo")).toBe(false)
  await expect(page.getByRole("button", nav("checks missing for demo"))).toBeVisible()

  // The same folder again is already added.
  await dismissToasts(page)
  await addButton.click()
  await field.fill(repo)
  await add.getByRole("button", nav("Add")).click()
  await expect(toasts(page).filter({ hasText: "already added as ppjrepo" })).toBeVisible()
  await expect(add).toHaveCount(0)

  // A plain folder is refused inline and the dialog stays.
  await dismissToasts(page)
  await addButton.click()
  await field.fill(join(home, "ppjplain"))
  await add.getByRole("button", nav("Add")).click()
  await expect(add.getByRole("alert")).toContainText(/not a git repo/i)
  await expect(add).toBeVisible()
  await add.getByRole("button", nav("Cancel")).click()
  await expect(add).toHaveCount(0)

  // A click on the row opens Epics filtered to that project.
  await page.getByRole("button", { name: /^ppjrepo/ }).click()
  await landed(page, /#\/epics$/, "Epics")
  await page.getByRole("button", nav("Project")).click()
  const list = page.getByRole("dialog", nav("Projects"))
  await expect(list.getByRole("checkbox", nav("ppjrepo"))).toBeChecked()
  await expect(list.getByRole("checkbox", nav("demo"))).not.toBeChecked()

  // Settings lists the new project, which has no epics.
  await page.goto(new URL("#/settings", page.url()).href)
  const scope = page.getByRole("combobox", nav("Settings scope"))
  await expect(scope.locator("option", { hasText: "Project: ppjrepo" })).toHaveCount(1)

  // Phone width: the page and both dialogs fit.
  await page.setViewportSize({ width: 390, height: 800 })
  await page.goto(new URL("#/projects", page.url()).href)
  await landed(page, /#\/projects$/, "Projects")
  await noSideScroll(page, 390)
  await addButton.click()
  await expect(add).toBeVisible()
  await expect
    .poll(async () => {
      const box = (await add.boundingBox())!
      return box.x + box.width
    })
    .toBeLessThanOrEqual(390)
  await expect.poll(() => add.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  await noSideScroll(page, 390)
  await add.getByRole("button", nav("Cancel")).click()
  await expect(add).toHaveCount(0)
  await page.getByRole("button", nav("checks missing for demo")).click()
  const phone = page.getByRole("dialog", nav("Set up checks · demo"))
  await expect(phone).toBeVisible()
  await expect
    .poll(async () => {
      const box = (await phone.boundingBox())!
      return box.x + box.width
    })
    .toBeLessThanOrEqual(390)
  await expect.poll(() => phone.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true)
  await noSideScroll(page, 390)
})
